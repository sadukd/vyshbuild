package application

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	deletes     int
	deleteErr   error
	createErr   error
	createCalls int
	events      *[]string
	submission  Submission
	submissions []SubmissionWithStudent
	assignment  Assignment
}

func (s *fakeStore) CreateSubmission(context.Context, int64, int64, string, []byte) (Submission, error) {
	s.createCalls++
	if s.createErr != nil {
		return Submission{}, s.createErr
	}
	return s.submission, nil
}
func (s *fakeStore) DeleteSubmission(context.Context, int64) error {
	s.deletes++
	if s.events != nil {
		*s.events = append(*s.events, "store_delete")
	}
	return s.deleteErr
}
func (s *fakeStore) GetSubmission(context.Context, int64) (Submission, error) {
	return s.submission, nil
}
func (s *fakeStore) GetAssignment(context.Context, int64) (Assignment, error) {
	return s.assignment, nil
}
func (s *fakeStore) ListAssignmentSubmissions(context.Context, int64) ([]SubmissionWithStudent, error) {
	return s.submissions, nil
}
func (s *fakeStore) FetchArtifact(context.Context, int64) (string, []byte, error) {
	return "main.go", []byte("package main"), nil
}

type fakeBuild struct {
	report      Report
	createErr   error
	createCalls int
	deleteErr   error
	events      *[]string
	deletes     []int64
	reports     []Report
}

func (b *fakeBuild) CreateReport(context.Context, int64, int64, int64) (Report, error) {
	b.createCalls++
	return b.report, b.createErr
}
func (b *fakeBuild) DeleteReport(_ context.Context, id int64) error {
	b.deletes = append(b.deletes, id)
	if b.events != nil {
		*b.events = append(*b.events, "build_delete")
	}
	return b.deleteErr
}
func (b *fakeBuild) ListBySubmission(context.Context, int64) ([]Report, error) { return b.reports, nil }
func (b *fakeBuild) ListByAssignment(context.Context, int64) ([]Report, error) { return b.reports, nil }

func TestSubmissionSagaFailedReportIsNormalResult(t *testing.T) {
	store, build := sagaFakes()
	build.report.Status, build.report.Success = "FAILED", false
	saga, _ := NewSubmissionSaga(store, build)
	result, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if result.Report.Status != "FAILED" || store.deletes != 0 {
		t.Fatalf("result=%+v deletes=%d", result, store.deletes)
	}
}

func TestSubmissionSagaCompensatesConfirmedBuildFailure(t *testing.T) {
	store, build := sagaFakes()
	build.createErr = &APIError{Status: 502, Code: "REPORT_SAVE_FAILED", Kind: ErrKnownNoReport}
	saga, _ := NewSubmissionSaga(store, build)
	_, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	if err == nil || store.deletes != 1 {
		t.Fatalf("err=%v deletes=%d", err, store.deletes)
	}
}

func TestSubmissionSagaDoesNotCompensateUnknownBuildOutcome(t *testing.T) {
	store, build := sagaFakes()
	build.createErr = &APIError{Status: 504, Code: "BUILD_OUTCOME_UNKNOWN", Kind: ErrUnknownOutcome}
	saga, _ := NewSubmissionSaga(store, build)
	_, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	if err == nil || store.deletes != 0 {
		t.Fatalf("err=%v deletes=%d", err, store.deletes)
	}
}

func TestSubmissionSagaDoesNotCallBuildWhenStoreRejects(t *testing.T) {
	store, build := sagaFakes()
	store.createErr = errors.New("store rejected request")
	saga, _ := NewSubmissionSaga(store, build)
	if _, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x")); err == nil {
		t.Fatal("Submit() succeeded")
	}
	if build.createCalls != 0 || store.deletes != 0 {
		t.Fatalf("build calls=%d store deletes=%d", build.createCalls, store.deletes)
	}
}

func TestSubmissionSagaDeletesKnownReportBeforeSubmission(t *testing.T) {
	store, build := sagaFakes()
	events := []string{}
	store.events, build.events = &events, &events
	build.report.Status = "UNKNOWN"
	saga, _ := NewSubmissionSaga(store, build)
	_, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	if err == nil {
		t.Fatal("Submit() succeeded with an invalid report")
	}
	if len(events) != 2 || events[0] != "build_delete" || events[1] != "store_delete" {
		t.Fatalf("compensation order = %v", events)
	}
}

func TestSubmissionSagaReportsFailedCompensation(t *testing.T) {
	store, build := sagaFakes()
	build.createErr = &APIError{Status: 502, Code: "REPORT_SAVE_FAILED", Kind: ErrKnownNoReport}
	store.deleteErr = errors.New("delete confirmation lost")
	saga, _ := NewSubmissionSaga(store, build)
	_, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "COMPENSATION_FAILED" {
		t.Fatalf("error = %v", err)
	}
}

func TestSummaryUsesNOReportAndLatestReport(t *testing.T) {
	store, build := sagaFakes()
	store.assignment = Assignment{ID: 2, Title: "Assignment"}
	store.submissions = []SubmissionWithStudent{
		{Submission: store.submission, StudentName: "Student"},
		{Submission: Submission{ID: 12, StudentID: 1, AssignmentID: 2, Artifact: Artifact{ID: 22}}, StudentName: "Student"},
	}
	old := build.report
	old.Status, old.Success, old.CreatedAt = "FAILED", false, time.Unix(1, 0)
	latest := old
	latest.ID, latest.Status, latest.Success, latest.CreatedAt = 42, "PASSED", true, time.Unix(2, 0)
	build.reports = []Report{latest, old}
	summary, err := NewSummaryService(store, build)
	if err != nil {
		t.Fatal(err)
	}
	result, err := summary.Load(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if result.Submissions[0].Status != "PASSED" || result.Submissions[0].Report.ID != 42 || result.Submissions[1].Status != "NO_REPORT" || result.Counts.Passed != 1 || result.Counts.NoReport != 1 {
		t.Fatalf("unexpected summary: %+v", result)
	}
}

func TestSubmissionSagaBuildErrorSentinelIsDetected(t *testing.T) {
	store, build := sagaFakes()
	build.createErr = errors.Join(ErrKnownNoReport, errors.New("validation rejected"))
	saga, _ := NewSubmissionSaga(store, build)
	_, err := saga.Submit(context.Background(), 1, 2, "main.go", []byte("x"))
	if err == nil || store.deletes != 1 {
		t.Fatalf("err=%v deletes=%d", err, store.deletes)
	}
}

func sagaFakes() (*fakeStore, *fakeBuild) {
	now := time.Now()
	store := &fakeStore{submission: Submission{ID: 10, StudentID: 1, AssignmentID: 2, CreatedAt: now, Artifact: Artifact{ID: 20, Filename: "main.go", SizeBytes: 1}}}
	build := &fakeBuild{report: Report{ID: 30, SubmissionID: 10, AssignmentID: 2, ArtifactID: 20, Status: "PASSED", Success: true, Details: []Rule{{Code: "source_exists", Passed: true}}, CreatedAt: now}}
	return store, build
}
