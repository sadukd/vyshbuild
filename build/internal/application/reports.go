package application

import (
	"context"
	"errors"
	"time"

	"vyshbuild/build/internal/domain"
)

var (
	ErrInvalidRequest      = errors.New("invalid report request")
	ErrReportNotFound      = errors.New("build report not found")
	ErrStoreUnavailable    = errors.New("store service unavailable")
	ErrStoreTimeout        = errors.New("store request timed out")
	ErrArtifactUnavailable = errors.New("artifact could not be fetched")
	ErrArtifactTooLarge    = errors.New("artifact exceeds analysis limit")
	ErrCommitUnknown       = errors.New("report commit outcome is unknown")
)

type Analyzer interface {
	Analyze(filename string, content []byte) []domain.Rule
}

type ArtifactFetcher interface {
	FetchArtifact(context.Context, int64) (filename string, content []byte, err error)
}

type ReportRepository interface {
	Create(context.Context, domain.Report) (domain.Report, error)
	FindLatest(context.Context, int64, int64, int64) (domain.Report, error)
	Get(context.Context, int64) (domain.Report, error)
	ListBySubmission(context.Context, int64) ([]domain.Report, error)
	ListByAssignment(context.Context, int64) ([]domain.Report, error)
	Delete(context.Context, int64) error
}

type Service struct {
	artifacts ArtifactFetcher
	analyzer  Analyzer
	reports   ReportRepository
}

func NewService(artifacts ArtifactFetcher, analyzer Analyzer, reports ReportRepository) (*Service, error) {
	if artifacts == nil || analyzer == nil || reports == nil {
		return nil, ErrInvalidRequest
	}
	return &Service{artifacts: artifacts, analyzer: analyzer, reports: reports}, nil
}

func (s *Service) CreateReport(ctx context.Context, submissionID, assignmentID, artifactID int64) (domain.Report, error) {
	if submissionID <= 0 || assignmentID <= 0 || artifactID <= 0 {
		return domain.Report{}, ErrInvalidRequest
	}
	filename, content, err := s.artifacts.FetchArtifact(ctx, artifactID)
	if err != nil {
		return domain.Report{}, err
	}
	rules := s.analyzer.Analyze(filename, content)
	report, err := domain.NewReport(submissionID, assignmentID, artifactID, rules)
	if err != nil {
		return domain.Report{}, err
	}
	saved, err := s.reports.Create(ctx, report)
	if err == nil {
		return saved, nil
	}
	if errors.Is(err, ErrCommitUnknown) {
		checkCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		confirmed, checkErr := s.reports.FindLatest(checkCtx, submissionID, assignmentID, artifactID)
		if checkErr == nil {
			return confirmed, nil
		}
		return domain.Report{}, ErrCommitUnknown
	}
	return domain.Report{}, err
}

func (s *Service) GetReport(ctx context.Context, id int64) (domain.Report, error) {
	if id <= 0 {
		return domain.Report{}, ErrInvalidRequest
	}
	return s.reports.Get(ctx, id)
}

func (s *Service) ListBySubmission(ctx context.Context, id int64) ([]domain.Report, error) {
	if id <= 0 {
		return nil, ErrInvalidRequest
	}
	return s.reports.ListBySubmission(ctx, id)
}

func (s *Service) ListByAssignment(ctx context.Context, id int64) ([]domain.Report, error) {
	if id <= 0 {
		return nil, ErrInvalidRequest
	}
	return s.reports.ListByAssignment(ctx, id)
}

func (s *Service) DeleteReport(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidRequest
	}
	return s.reports.Delete(ctx, id)
}
