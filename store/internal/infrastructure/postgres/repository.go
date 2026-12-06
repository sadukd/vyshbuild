package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"vyshbuild/store/internal/application"
	"vyshbuild/store/internal/domain"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) CreateStudent(ctx context.Context, student domain.Student) (domain.Student, error) {
	var id int64
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, "INSERT INTO students(name) VALUES($1) RETURNING id,created_at", student.Name()).Scan(&id, &createdAt)
	if err != nil {
		return domain.Student{}, fmt.Errorf("insert student: %w", err)
	}
	return domain.RestoreStudent(id, student.Name(), createdAt)
}

func (r *Repository) ListStudents(ctx context.Context) ([]domain.Student, error) {
	rows, err := r.pool.Query(ctx, "SELECT id,name,created_at FROM students ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list students: %w", err)
	}
	defer rows.Close()
	students := []domain.Student{}
	for rows.Next() {
		var id int64
		var name string
		var createdAt time.Time
		if err := rows.Scan(&id, &name, &createdAt); err != nil {
			return nil, fmt.Errorf("scan student: %w", err)
		}
		student, err := domain.RestoreStudent(id, name, createdAt)
		if err != nil {
			return nil, fmt.Errorf("restore student: %w", err)
		}
		students = append(students, student)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate students: %w", err)
	}
	return students, nil
}

func (r *Repository) GetStudent(ctx context.Context, id int64) (domain.Student, error) {
	var studentID int64
	var name string
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, "SELECT id,name,created_at FROM students WHERE id=$1", id).Scan(&studentID, &name, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Student{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Student{}, fmt.Errorf("get student: %w", err)
	}
	student, err := domain.RestoreStudent(studentID, name, createdAt)
	if err != nil {
		return domain.Student{}, fmt.Errorf("restore student: %w", err)
	}
	return student, nil
}

func (r *Repository) CreateAssignment(ctx context.Context, assignment domain.Assignment) (domain.Assignment, error) {
	var id int64
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, "INSERT INTO assignments(title,description) VALUES($1,$2) RETURNING id,created_at", assignment.Title(), assignment.Description()).Scan(&id, &createdAt)
	if err != nil {
		return domain.Assignment{}, fmt.Errorf("insert assignment: %w", err)
	}
	return domain.RestoreAssignment(id, assignment.Title(), assignment.Description(), createdAt)
}

func (r *Repository) ListAssignments(ctx context.Context) ([]domain.Assignment, error) {
	rows, err := r.pool.Query(ctx, "SELECT id,title,description,created_at FROM assignments ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list assignments: %w", err)
	}
	defer rows.Close()
	assignments := []domain.Assignment{}
	for rows.Next() {
		var id int64
		var title, description string
		var createdAt time.Time
		if err := rows.Scan(&id, &title, &description, &createdAt); err != nil {
			return nil, fmt.Errorf("scan assignment: %w", err)
		}
		assignment, err := domain.RestoreAssignment(id, title, description, createdAt)
		if err != nil {
			return nil, fmt.Errorf("restore assignment: %w", err)
		}
		assignments = append(assignments, assignment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assignments: %w", err)
	}
	return assignments, nil
}

func (r *Repository) GetAssignment(ctx context.Context, id int64) (domain.Assignment, error) {
	var assignmentID int64
	var title, description string
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, "SELECT id,title,description,created_at FROM assignments WHERE id=$1", id).Scan(&assignmentID, &title, &description, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Assignment{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Assignment{}, fmt.Errorf("get assignment: %w", err)
	}
	assignment, err := domain.RestoreAssignment(assignmentID, title, description, createdAt)
	if err != nil {
		return domain.Assignment{}, fmt.Errorf("restore assignment: %w", err)
	}
	return assignment, nil
}

func (r *Repository) CreateSubmission(ctx context.Context, submission domain.Submission, key string) (domain.Submission, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("begin submission transaction: %w", err)
	}
	rollback := func() { _ = tx.Rollback(context.Background()) }
	var submissionID int64
	var artifactID int64
	var createdAt time.Time
	studentID, assignmentID, artifact := submission.StudentID(), submission.AssignmentID(), submission.Artifact()
	err = tx.QueryRow(ctx, "INSERT INTO submissions(student_id,assignment_id) VALUES($1,$2) RETURNING id,created_at", studentID, assignmentID).Scan(&submissionID, &createdAt)
	if err == nil {
		err = tx.QueryRow(ctx, "INSERT INTO artifacts(submission_id,filename,storage_key,size_bytes) VALUES($1,$2,$3,$4) RETURNING id", submissionID, artifact.Filename(), key, artifact.SizeBytes()).Scan(&artifactID)
	}
	if err != nil {
		rollback()
		var postgresErr *pgconn.PgError
		if errors.As(err, &postgresErr) && postgresErr.Code == "23503" {
			return domain.Submission{}, application.ErrNotFound
		}
		return domain.Submission{}, fmt.Errorf("insert submission aggregate: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Submission{}, errors.Join(application.ErrCommitUnknown, err)
	}
	artifact, err = artifact.WithStorageKey(key)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("set artifact storage key: %w", err)
	}
	artifact, err = domain.RestoreArtifact(artifactID, artifact.Filename(), artifact.StorageKey(), artifact.SizeBytes())
	if err != nil {
		return domain.Submission{}, fmt.Errorf("restore saved artifact: %w", err)
	}
	submission, err = domain.RestoreSubmission(submissionID, studentID, assignmentID, createdAt, artifact)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("restore saved submission: %w", err)
	}
	return submission, nil
}

func (r *Repository) FindSubmissionByStorageKey(ctx context.Context, key string) (domain.Submission, error) {
	submission, err := scanSubmission(r.pool.QueryRow(ctx, submissionSelect+" WHERE a.storage_key=$1", key))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Submission{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Submission{}, fmt.Errorf("verify submission by storage key: %w", err)
	}
	return submission, nil
}

func (r *Repository) GetSubmission(ctx context.Context, id int64) (domain.Submission, error) {
	submission, err := scanSubmission(r.pool.QueryRow(ctx, submissionSelect+" WHERE s.id=$1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Submission{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Submission{}, fmt.Errorf("get submission: %w", err)
	}
	return submission, nil
}

func (r *Repository) GetSubmissionByArtifactID(ctx context.Context, id int64) (domain.Submission, error) {
	submission, err := scanSubmission(r.pool.QueryRow(ctx, submissionSelect+" WHERE a.id=$1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Submission{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Submission{}, fmt.Errorf("get artifact metadata: %w", err)
	}
	return submission, nil
}

func (r *Repository) DeleteSubmission(ctx context.Context, id int64) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin submission deletion: %w", err)
	}
	var key string
	if err := tx.QueryRow(ctx, "SELECT storage_key FROM artifacts WHERE submission_id=$1", id).Scan(&key); errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(context.Background())
		return "", application.ErrNotFound
	} else if err != nil {
		_ = tx.Rollback(context.Background())
		return "", fmt.Errorf("load artifact key for deletion: %w", err)
	}
	tag, err := tx.Exec(ctx, "DELETE FROM submissions WHERE id=$1", id)
	if err != nil {
		_ = tx.Rollback(context.Background())
		return "", fmt.Errorf("delete submission metadata: %w", err)
	}
	if tag.RowsAffected() == 0 {
		_ = tx.Rollback(context.Background())
		return "", application.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return "", errors.Join(application.ErrCommitUnknown, err)
	}
	return key, nil
}

func (r *Repository) ListAssignmentSubmissions(ctx context.Context, id int64) ([]application.SubmissionView, error) {
	rows, err := r.pool.Query(ctx, "SELECT s.id,s.student_id,st.name,s.assignment_id,s.created_at,a.id,a.filename,a.storage_key,a.size_bytes FROM submissions s JOIN students st ON st.id=s.student_id JOIN artifacts a ON a.submission_id=s.id WHERE s.assignment_id=$1 ORDER BY s.created_at DESC,s.id DESC", id)
	if err != nil {
		return nil, fmt.Errorf("list assignment submissions: %w", err)
	}
	defer rows.Close()
	items := []application.SubmissionView{}
	for rows.Next() {
		var submissionID, studentID, assignmentID, artifactID, sizeBytes int64
		var studentName, filename, storageKey string
		var createdAt time.Time
		if err := rows.Scan(&submissionID, &studentID, &studentName, &assignmentID, &createdAt, &artifactID, &filename, &storageKey, &sizeBytes); err != nil {
			return nil, fmt.Errorf("scan assignment submission: %w", err)
		}
		artifact, err := domain.RestoreArtifact(artifactID, filename, storageKey, sizeBytes)
		if err != nil {
			return nil, fmt.Errorf("restore assignment artifact: %w", err)
		}
		submission, err := domain.RestoreSubmission(submissionID, studentID, assignmentID, createdAt, artifact)
		if err != nil {
			return nil, fmt.Errorf("restore assignment submission: %w", err)
		}
		item := application.SubmissionView{Submission: submission, StudentName: studentName}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assignment submissions: %w", err)
	}
	return items, nil
}

const submissionSelect = `SELECT s.id,s.student_id,s.assignment_id,s.created_at,a.id,a.filename,a.storage_key,a.size_bytes
FROM submissions s JOIN artifacts a ON a.submission_id=s.id`

type rowScanner interface{ Scan(...any) error }

func scanSubmission(row rowScanner) (domain.Submission, error) {
	var submissionID, studentID, assignmentID, artifactID, sizeBytes int64
	var createdAt time.Time
	var filename, storageKey string
	if err := row.Scan(&submissionID, &studentID, &assignmentID, &createdAt, &artifactID, &filename, &storageKey, &sizeBytes); err != nil {
		return domain.Submission{}, err
	}
	artifact, err := domain.RestoreArtifact(artifactID, filename, storageKey, sizeBytes)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("restore artifact: %w", err)
	}
	submission, err := domain.RestoreSubmission(submissionID, studentID, assignmentID, createdAt, artifact)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("restore submission: %w", err)
	}
	return submission, nil
}
