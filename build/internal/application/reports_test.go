package application

import (
	"context"
	"errors"
	"testing"

	"vyshbuild/build/internal/domain"
)

type fakeAnalyzer struct{ rules []domain.Rule }

func (a fakeAnalyzer) Analyze(string, []byte) []domain.Rule { return a.rules }

type fakeFetcher struct {
	filename string
	content  []byte
	err      error
}

func (f fakeFetcher) FetchArtifact(context.Context, int64) (string, []byte, error) {
	return f.filename, f.content, f.err
}

type fakeReports struct {
	created   domain.Report
	find      domain.Report
	createErr error
	findErr   error
}

func (r *fakeReports) Create(_ context.Context, report domain.Report) (domain.Report, error) {
	r.created = report
	return r.created, r.createErr
}
func (r *fakeReports) FindLatest(context.Context, int64, int64, int64) (domain.Report, error) {
	return r.find, r.findErr
}
func (r *fakeReports) Get(context.Context, int64) (domain.Report, error) { return domain.Report{}, nil }
func (r *fakeReports) ListBySubmission(context.Context, int64) ([]domain.Report, error) {
	return nil, nil
}
func (r *fakeReports) ListByAssignment(context.Context, int64) ([]domain.Report, error) {
	return nil, nil
}
func (r *fakeReports) Delete(context.Context, int64) error { return nil }

func TestCreateReportSavesDomainResultForPassedAndFailedAnalysis(t *testing.T) {
	tests := []struct {
		name   string
		rules  []domain.Rule
		status string
	}{
		{"passed", []domain.Rule{domain.NewRule("NON_EMPTY", true)}, domain.StatusPassed},
		{"failed", []domain.Rule{domain.NewRule("NON_EMPTY", false)}, domain.StatusFailed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reports := &fakeReports{}
			service, err := NewService(fakeFetcher{filename: "main.go", content: []byte("source")}, fakeAnalyzer{rules: test.rules}, reports)
			if err != nil {
				t.Fatal(err)
			}
			created, err := service.CreateReport(context.Background(), 1, 2, 3)
			if err != nil {
				t.Fatal(err)
			}
			if reports.created.Status() != test.status || created.Status() != test.status {
				t.Fatalf("saved/result status = %q/%q, want %q", reports.created.Status(), created.Status(), test.status)
			}
		})
	}
}

func TestCreateReportConfirmsAmbiguousCommitByQuery(t *testing.T) {
	report, err := domain.NewReport(1, 2, 3, []domain.Rule{domain.NewRule("NON_EMPTY", true)})
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := domain.RestoreReport(9, 1, 2, 3, domain.StatusPassed, report.Details(), report.CreatedAt())
	if err != nil {
		t.Fatal(err)
	}
	reports := &fakeReports{createErr: ErrCommitUnknown, find: confirmed}
	service, _ := NewService(fakeFetcher{filename: "main.go", content: []byte("source")}, fakeAnalyzer{rules: report.Details()}, reports)
	got, err := service.CreateReport(context.Background(), 1, 2, 3)
	if err != nil || got.ID() != 9 {
		t.Fatalf("CreateReport = %#v, %v", got, err)
	}
}

func TestCreateReportPreservesUnknownCommit(t *testing.T) {
	reports := &fakeReports{createErr: ErrCommitUnknown, findErr: errors.New("database unavailable")}
	service, _ := NewService(fakeFetcher{filename: "main.go", content: []byte("source")}, fakeAnalyzer{rules: []domain.Rule{domain.NewRule("NON_EMPTY", true)}}, reports)
	_, err := service.CreateReport(context.Background(), 1, 2, 3)
	if !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("error = %v, want unknown commit", err)
	}
}
