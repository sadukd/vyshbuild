package application

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type APIError struct {
	Status       int
	Code         string
	Message      string
	SubmissionID int64
	Stage        string
	Kind         error
}

func (e *APIError) Error() string { return e.Message }
func (e *APIError) Unwrap() error { return e.Kind }

var (
	ErrKnownNoReport     = errors.New("Build confirmed report was not created")
	ErrUnknownOutcome    = errors.New("dependency outcome is unknown")
	ErrInvalidDependency = errors.New("dependency returned invalid data")
)

type Artifact struct {
	ID        int64  `json:"id"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
}

type Submission struct {
	ID           int64     `json:"id"`
	StudentID    int64     `json:"student_id"`
	AssignmentID int64     `json:"assignment_id"`
	CreatedAt    time.Time `json:"created_at"`
	Artifact     Artifact  `json:"artifact"`
}

type Assignment struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Rule struct {
	Code   string `json:"code"`
	Passed bool   `json:"passed"`
}

type Report struct {
	ID           int64     `json:"id"`
	SubmissionID int64     `json:"submission_id"`
	AssignmentID int64     `json:"assignment_id"`
	ArtifactID   int64     `json:"artifact_id"`
	Status       string    `json:"status"`
	Success      bool      `json:"success"`
	Details      []Rule    `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
}

type SubmissionWithStudent struct {
	Submission
	StudentName string `json:"student_name"`
}

type SummaryRow struct {
	Submission SubmissionWithStudent `json:"submission"`
	Report     *Report               `json:"report,omitempty"`
	Status     string                `json:"status"`
}

type SummaryCounts struct {
	Total    int `json:"total"`
	Passed   int `json:"passed"`
	Failed   int `json:"failed"`
	NoReport int `json:"no_report"`
}

type Summary struct {
	Assignment  Assignment    `json:"assignment"`
	Submissions []SummaryRow  `json:"submissions"`
	Counts      SummaryCounts `json:"counts"`
}

type Store interface {
	CreateSubmission(context.Context, int64, int64, string, []byte) (Submission, error)
	DeleteSubmission(context.Context, int64) error
	GetSubmission(context.Context, int64) (Submission, error)
	GetAssignment(context.Context, int64) (Assignment, error)
	ListAssignmentSubmissions(context.Context, int64) ([]SubmissionWithStudent, error)
	FetchArtifact(context.Context, int64) (string, []byte, error)
}

type Build interface {
	CreateReport(context.Context, int64, int64, int64) (Report, error)
	DeleteReport(context.Context, int64) error
	ListBySubmission(context.Context, int64) ([]Report, error)
	ListByAssignment(context.Context, int64) ([]Report, error)
}

type SubmissionSaga struct {
	store Store
	build Build
}

func NewSubmissionSaga(store Store, build Build) (*SubmissionSaga, error) {
	if store == nil || build == nil {
		return nil, fmt.Errorf("submission saga dependencies are required")
	}
	return &SubmissionSaga{store: store, build: build}, nil
}

type SubmissionResult struct {
	Submission Submission `json:"submission"`
	Report     Report     `json:"report"`
}

func (s *SubmissionSaga) Submit(ctx context.Context, studentID, assignmentID int64, filename string, content []byte) (SubmissionResult, error) {
	submission, err := s.store.CreateSubmission(ctx, studentID, assignmentID, filename, content)
	if err != nil {
		return SubmissionResult{}, err
	}
	if submission.ID <= 0 {
		return SubmissionResult{}, sagaError(502, "STORE_OUTCOME_UNKNOWN", "Store created a submission but its identifier is unavailable", 0, "store_response", ErrUnknownOutcome)
	}
	if submission.StudentID != studentID || submission.AssignmentID != assignmentID || submission.Artifact.ID <= 0 {
		if cleanupErr := s.compensateStore(submission.ID); cleanupErr != nil {
			return SubmissionResult{}, sagaError(500, "COMPENSATION_FAILED", "Store returned invalid data and cleanup failed", submission.ID, "store_delete", cleanupErr)
		}
		return SubmissionResult{}, sagaError(502, "DEPENDENCY_INVALID", "Store returned invalid submission data; the submission was removed", submission.ID, "store_response", ErrInvalidDependency)
	}
	report, err := s.build.CreateReport(ctx, submission.ID, submission.AssignmentID, submission.Artifact.ID)
	if err != nil {
		if errors.Is(err, ErrKnownNoReport) {
			if cleanupErr := s.compensateStore(submission.ID); cleanupErr != nil {
				return SubmissionResult{}, sagaError(500, "COMPENSATION_FAILED", "Could not confirm submission compensation", submission.ID, "store_delete", cleanupErr)
			}
			return SubmissionResult{}, withSagaContext(err, submission.ID, "build_create_report")
		}
		return SubmissionResult{}, withSagaContext(err, submission.ID, "build_create_report")
	}
	if !validReport(report, submission) {
		if report.ID > 0 && report.SubmissionID == submission.ID {
			if err := s.compensateReportAndSubmission(report.ID, submission.ID); err != nil {
				return SubmissionResult{}, err
			}
			return SubmissionResult{}, sagaError(502, "DEPENDENCY_INVALID", "Build returned an invalid report; created data was compensated", submission.ID, "build_response", ErrInvalidDependency)
		}
		return SubmissionResult{}, sagaError(502, "BUILD_OUTCOME_UNKNOWN", "Build returned an invalid success response; report may have been created", submission.ID, "build_create_report", ErrUnknownOutcome)
	}
	return SubmissionResult{Submission: submission, Report: report}, nil
}

func validReport(report Report, submission Submission) bool {
	return report.ID > 0 && report.SubmissionID == submission.ID && report.AssignmentID == submission.AssignmentID && report.ArtifactID == submission.Artifact.ID &&
		(report.Status == "PASSED" || report.Status == "FAILED") && report.Success == (report.Status == "PASSED") && len(report.Details) > 0 && !report.CreatedAt.IsZero()
}

func (s *SubmissionSaga) compensateStore(id int64) error {
	if id <= 0 {
		return fmt.Errorf("submission identifier is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.store.DeleteSubmission(ctx, id)
}

func (s *SubmissionSaga) compensateReportAndSubmission(reportID, submissionID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.build.DeleteReport(ctx, reportID); err != nil {
		return sagaError(500, "COMPENSATION_FAILED", "Could not confirm Build report deletion", submissionID, "build_delete_report", err)
	}
	if err := s.store.DeleteSubmission(ctx, submissionID); err != nil {
		return sagaError(500, "COMPENSATION_FAILED", "Report was removed but submission cleanup was not confirmed", submissionID, "store_delete_submission", err)
	}
	return nil
}

type SummaryService struct {
	store Store
	build Build
}

func NewSummaryService(store Store, build Build) (*SummaryService, error) {
	if store == nil || build == nil {
		return nil, fmt.Errorf("summary dependencies are required")
	}
	return &SummaryService{store: store, build: build}, nil
}

func (s *SummaryService) Load(ctx context.Context, assignmentID int64) (Summary, error) {
	if assignmentID <= 0 {
		return Summary{}, sagaError(400, "INVALID_ID", "Invalid assignment id", 0, "summary", nil)
	}
	assignment, err := s.store.GetAssignment(ctx, assignmentID)
	if err != nil {
		return Summary{}, err
	}
	if assignment.ID != assignmentID {
		return Summary{}, sagaError(502, "DEPENDENCY_INVALID", "Store returned an invalid assignment", 0, "summary_store", ErrInvalidDependency)
	}
	submissions, err := s.store.ListAssignmentSubmissions(ctx, assignmentID)
	if err != nil {
		return Summary{}, err
	}
	for _, item := range submissions {
		if item.ID <= 0 || item.StudentID <= 0 || item.AssignmentID != assignmentID || item.Artifact.ID <= 0 || item.StudentName == "" {
			return Summary{}, sagaError(502, "DEPENDENCY_INVALID", "Store returned invalid submission data", 0, "summary_store", ErrInvalidDependency)
		}
	}
	reports, err := s.build.ListByAssignment(ctx, assignmentID)
	if err != nil {
		return Summary{}, err
	}
	bySubmission := make(map[int64]Report, len(reports))
	for _, report := range reports {
		if report.ID <= 0 || report.SubmissionID <= 0 || report.AssignmentID != assignmentID || (report.Status != "PASSED" && report.Status != "FAILED") || report.Success != (report.Status == "PASSED") {
			return Summary{}, sagaError(502, "DEPENDENCY_INVALID", "Build returned invalid report data", 0, "summary_build", ErrInvalidDependency)
		}
		if _, exists := bySubmission[report.SubmissionID]; !exists {
			bySubmission[report.SubmissionID] = report
		}
	}
	result := Summary{Assignment: assignment, Submissions: make([]SummaryRow, 0, len(submissions))}
	for _, submission := range submissions {
		row := SummaryRow{Submission: submission, Status: "NO_REPORT"}
		if report, exists := bySubmission[submission.ID]; exists {
			reportCopy := report
			row.Report = &reportCopy
			row.Status = report.Status
			if report.Status == "PASSED" {
				result.Counts.Passed++
			} else {
				result.Counts.Failed++
			}
		} else {
			result.Counts.NoReport++
		}
		result.Submissions = append(result.Submissions, row)
	}
	result.Counts.Total = len(result.Submissions)
	return result, nil
}

func sagaError(status int, code, message string, submissionID int64, stage string, kind error) *APIError {
	return &APIError{Status: status, Code: code, Message: message, SubmissionID: submissionID, Stage: stage, Kind: kind}
}

func withSagaContext(err error, submissionID int64, stage string) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		copyErr := *apiErr
		copyErr.SubmissionID = submissionID
		copyErr.Stage = stage
		return &copyErr
	}
	return sagaError(502, "BUILD_OUTCOME_UNKNOWN", "Build response was lost; report creation outcome is unknown", submissionID, stage, ErrUnknownOutcome)
}
