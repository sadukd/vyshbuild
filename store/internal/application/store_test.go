package application

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"vyshbuild/store/internal/domain"
)

type fakeRepository struct {
	createErr error
	find      domain.Submission
	findErr   error
	deleteKey string
	deleteErr error
}

func (r *fakeRepository) CreateStudent(context.Context, domain.Student) (domain.Student, error) {
	return domain.Student{}, nil
}
func (r *fakeRepository) ListStudents(context.Context) ([]domain.Student, error) { return nil, nil }
func (r *fakeRepository) GetStudent(context.Context, int64) (domain.Student, error) {
	return domain.Student{}, nil
}
func (r *fakeRepository) CreateAssignment(context.Context, domain.Assignment) (domain.Assignment, error) {
	return domain.Assignment{}, nil
}
func (r *fakeRepository) ListAssignments(context.Context) ([]domain.Assignment, error) {
	return nil, nil
}
func (r *fakeRepository) GetAssignment(context.Context, int64) (domain.Assignment, error) {
	return domain.Assignment{}, nil
}
func (r *fakeRepository) CreateSubmission(context.Context, domain.Submission, string) (domain.Submission, error) {
	return domain.Submission{}, r.createErr
}
func (r *fakeRepository) FindSubmissionByStorageKey(context.Context, string) (domain.Submission, error) {
	return r.find, r.findErr
}
func (r *fakeRepository) GetSubmission(context.Context, int64) (domain.Submission, error) {
	return domain.Submission{}, nil
}
func (r *fakeRepository) GetSubmissionByArtifactID(context.Context, int64) (domain.Submission, error) {
	return domain.Submission{}, nil
}
func (r *fakeRepository) DeleteSubmission(context.Context, int64) (string, error) {
	return r.deleteKey, r.deleteErr
}
func (r *fakeRepository) ListAssignmentSubmissions(context.Context, int64) ([]SubmissionView, error) {
	return nil, nil
}

type fakeFiles struct {
	key, deleteKey string
	size           int64
	deleteErr      error
	deleted        []string
}

func (f *fakeFiles) Save(_ context.Context, _ io.Reader, limit int64) (string, int64, error) {
	if f.size > limit {
		return "", 0, ErrTooLarge
	}
	return f.key, f.size, nil
}
func (f *fakeFiles) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (f *fakeFiles) Delete(_ context.Context, key string) error {
	f.deleted = append(f.deleted, key)
	return f.deleteErr
}

func TestCreateSubmissionCleansFileAfterConfirmedRepositoryFailure(t *testing.T) {
	repo := &fakeRepository{createErr: errors.New("insert failed")}
	files := &fakeFiles{key: "artifact-key", size: 12}
	service, _ := NewService(repo, files, 100)
	_, err := service.CreateSubmission(context.Background(), 1, 2, "main.go", strings.NewReader("source"))
	if err == nil || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("CreateSubmission error = %v, want confirmed failure", err)
	}
	if len(files.deleted) != 1 || files.deleted[0] != "artifact-key" {
		t.Fatalf("deleted keys = %v", files.deleted)
	}
}

func TestCreateSubmissionRetainsFileWhenCommitOutcomeIsUnknown(t *testing.T) {
	confirmed, _ := domain.RestoreArtifact(22, "main.go", "artifact-key", 12)
	submission, _ := domain.RestoreSubmission(42, 1, 2, time.Now(), confirmed)
	repo := &fakeRepository{createErr: ErrCommitUnknown, find: submission}
	files := &fakeFiles{key: "artifact-key", size: 12}
	service, _ := NewService(repo, files, 100)
	got, err := service.CreateSubmission(context.Background(), 1, 2, "main.go", strings.NewReader("source"))
	if err != nil || got.ID() != 42 {
		t.Fatalf("CreateSubmission = %#v, %v", got, err)
	}
	if len(files.deleted) != 0 {
		t.Fatalf("file removed after confirmed commit: %v", files.deleted)
	}
}

func TestCreateSubmissionDoesNotDeleteFileAfterUnresolvedCommit(t *testing.T) {
	repo := &fakeRepository{createErr: ErrCommitUnknown, findErr: errors.New("database unavailable")}
	files := &fakeFiles{key: "artifact-key", size: 12}
	service, _ := NewService(repo, files, 100)
	_, err := service.CreateSubmission(context.Background(), 1, 2, "main.go", strings.NewReader("source"))
	if !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("error = %v, want unknown commit", err)
	}
	if len(files.deleted) != 0 {
		t.Fatalf("file was removed after unresolved commit: %v", files.deleted)
	}
}

func TestDeleteSubmissionReportsIncompleteFileCleanup(t *testing.T) {
	repo := &fakeRepository{deleteKey: "artifact-key"}
	files := &fakeFiles{deleteErr: errors.New("disk error")}
	service, _ := NewService(repo, files, 100)
	err := service.DeleteSubmission(context.Background(), 42)
	if !errors.Is(err, ErrCompensation) {
		t.Fatalf("error = %v, want incomplete compensation", err)
	}
}
