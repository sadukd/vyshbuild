package application

import (
	"context"
	"errors"
	"io"
	"time"

	"vyshbuild/store/internal/domain"
)

var (
	ErrNotFound      = errors.New("entity not found")
	ErrInvalid       = errors.New("invalid request")
	ErrTooLarge      = errors.New("artifact exceeds configured limit")
	ErrCommitUnknown = errors.New("submission commit outcome is unknown")
	ErrCompensation  = errors.New("submission compensation incomplete")
)

type Repository interface {
	CreateStudent(context.Context, domain.Student) (domain.Student, error)
	ListStudents(context.Context) ([]domain.Student, error)
	GetStudent(context.Context, int64) (domain.Student, error)
	CreateAssignment(context.Context, domain.Assignment) (domain.Assignment, error)
	ListAssignments(context.Context) ([]domain.Assignment, error)
	GetAssignment(context.Context, int64) (domain.Assignment, error)
	CreateSubmission(context.Context, domain.Submission, string) (domain.Submission, error)
	FindSubmissionByStorageKey(context.Context, string) (domain.Submission, error)
	GetSubmission(context.Context, int64) (domain.Submission, error)
	GetSubmissionByArtifactID(context.Context, int64) (domain.Submission, error)
	DeleteSubmission(context.Context, int64) (string, error)
	ListAssignmentSubmissions(context.Context, int64) ([]SubmissionView, error)
}

type FileStorage interface {
	Save(context.Context, io.Reader, int64) (storageKey string, size int64, err error)
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type SubmissionView struct {
	Submission  domain.Submission
	StudentName string
}

type Service struct {
	repository Repository
	files      FileStorage
	maxBytes   int64
}

func NewService(repository Repository, files FileStorage, maxBytes int64) (*Service, error) {
	if repository == nil || files == nil || maxBytes <= 0 {
		return nil, ErrInvalid
	}
	return &Service{repository: repository, files: files, maxBytes: maxBytes}, nil
}

func (s *Service) CreateStudent(ctx context.Context, name string) (domain.Student, error) {
	student, err := domain.NewStudent(name)
	if err != nil {
		return domain.Student{}, err
	}
	return s.repository.CreateStudent(ctx, student)
}

func (s *Service) ListStudents(ctx context.Context) ([]domain.Student, error) {
	return s.repository.ListStudents(ctx)
}

func (s *Service) GetStudent(ctx context.Context, id int64) (domain.Student, error) {
	return s.repository.GetStudent(ctx, id)
}

func (s *Service) CreateAssignment(ctx context.Context, title, description string) (domain.Assignment, error) {
	assignment, err := domain.NewAssignment(title, description)
	if err != nil {
		return domain.Assignment{}, err
	}
	return s.repository.CreateAssignment(ctx, assignment)
}

func (s *Service) ListAssignments(ctx context.Context) ([]domain.Assignment, error) {
	return s.repository.ListAssignments(ctx)
}

func (s *Service) GetAssignment(ctx context.Context, id int64) (domain.Assignment, error) {
	return s.repository.GetAssignment(ctx, id)
}

func (s *Service) CreateSubmission(ctx context.Context, studentID, assignmentID int64, filename string, content io.Reader) (domain.Submission, error) {
	if studentID <= 0 || assignmentID <= 0 || content == nil {
		return domain.Submission{}, ErrInvalid
	}
	key, size, err := s.files.Save(ctx, content, s.maxBytes)
	if err != nil {
		if errors.Is(err, ErrTooLarge) {
			return domain.Submission{}, err
		}
		return domain.Submission{}, err
	}
	artifact, err := domain.NewArtifact(filename, size)
	if err != nil {
		if cleanupErr := s.files.Delete(context.Background(), key); cleanupErr != nil {
			return domain.Submission{}, errors.Join(ErrCompensation, err, cleanupErr)
		}
		return domain.Submission{}, err
	}
	artifact, err = artifact.WithStorageKey(key)
	if err != nil {
		if cleanupErr := s.files.Delete(context.Background(), key); cleanupErr != nil {
			return domain.Submission{}, errors.Join(ErrCompensation, err, cleanupErr)
		}
		return domain.Submission{}, err
	}
	submission, err := domain.NewSubmission(studentID, assignmentID, artifact)
	if err != nil {
		if cleanupErr := s.files.Delete(context.Background(), key); cleanupErr != nil {
			return domain.Submission{}, errors.Join(ErrCompensation, err, cleanupErr)
		}
		return domain.Submission{}, err
	}
	submission, err = s.repository.CreateSubmission(ctx, submission, key)
	if err == nil {
		return submission, nil
	}
	if errors.Is(err, ErrCommitUnknown) {
		checkCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		confirmed, checkErr := s.repository.FindSubmissionByStorageKey(checkCtx, key)
		if checkErr == nil {
			return confirmed, nil
		}
		// A failed lookup does not prove that COMMIT failed. Keep the file.
		return domain.Submission{}, ErrCommitUnknown
	}
	if cleanupErr := s.files.Delete(context.Background(), key); cleanupErr != nil {
		return domain.Submission{}, errors.Join(ErrCompensation, err, cleanupErr)
	}
	return domain.Submission{}, err
}

func (s *Service) GetSubmission(ctx context.Context, id int64) (domain.Submission, error) {
	return s.repository.GetSubmission(ctx, id)
}

func (s *Service) DeleteSubmission(ctx context.Context, id int64) error {
	key, err := s.repository.DeleteSubmission(ctx, id)
	if err != nil {
		return err
	}
	if err := s.files.Delete(ctx, key); err != nil {
		return errors.Join(ErrCompensation, err)
	}
	return nil
}

func (s *Service) GetArtifact(ctx context.Context, id int64) (string, io.ReadCloser, error) {
	submission, err := s.repository.GetSubmissionByArtifactID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	reader, err := s.files.Open(ctx, submission.Artifact().StorageKey())
	if err != nil {
		return "", nil, err
	}
	return submission.Artifact().Filename(), reader, nil
}

func (s *Service) ListAssignmentSubmissions(ctx context.Context, id int64) ([]SubmissionView, error) {
	return s.repository.ListAssignmentSubmissions(ctx, id)
}
