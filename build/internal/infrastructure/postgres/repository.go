package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vyshbuild/build/internal/application"
	"vyshbuild/build/internal/domain"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) Create(ctx context.Context, report domain.Report) (domain.Report, error) {
	details, err := json.Marshal(report.Details())
	if err != nil {
		return domain.Report{}, fmt.Errorf("encode report details: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Report{}, fmt.Errorf("begin report transaction: %w", err)
	}
	var id int64
	var createdAtTime time.Time
	err = tx.QueryRow(ctx, "INSERT INTO build_reports(submission_id,assignment_id,artifact_id,status,details) VALUES($1,$2,$3,$4,$5) RETURNING id,created_at", report.SubmissionID(), report.AssignmentID(), report.ArtifactID(), report.Status(), details).Scan(&id, &createdAtTime)
	if err != nil {
		_ = tx.Rollback(context.Background())
		return domain.Report{}, fmt.Errorf("insert report: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Report{}, errors.Join(application.ErrCommitUnknown, err)
	}
	return domain.RestoreReport(id, report.SubmissionID(), report.AssignmentID(), report.ArtifactID(), report.Status(), report.Details(), createdAtTime)
}

func (r *Repository) FindLatest(ctx context.Context, submissionID, assignmentID, artifactID int64) (domain.Report, error) {
	return r.getOne(ctx, `SELECT id,submission_id,assignment_id,artifact_id,status,details,created_at
FROM build_reports WHERE submission_id=$1 AND assignment_id=$2 AND artifact_id=$3
ORDER BY created_at DESC,id DESC LIMIT 1`, submissionID, assignmentID, artifactID)
}

func (r *Repository) Get(ctx context.Context, id int64) (domain.Report, error) {
	return r.getOne(ctx, "SELECT id,submission_id,assignment_id,artifact_id,status,details,created_at FROM build_reports WHERE id=$1", id)
}

func (r *Repository) ListBySubmission(ctx context.Context, id int64) ([]domain.Report, error) {
	return r.list(ctx, "SELECT id,submission_id,assignment_id,artifact_id,status,details,created_at FROM build_reports WHERE submission_id=$1 ORDER BY created_at DESC,id DESC", id)
}

func (r *Repository) ListByAssignment(ctx context.Context, id int64) ([]domain.Report, error) {
	return r.list(ctx, "SELECT id,submission_id,assignment_id,artifact_id,status,details,created_at FROM build_reports WHERE assignment_id=$1 ORDER BY created_at DESC,id DESC", id)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM build_reports WHERE id=$1", id)
	if err != nil {
		return fmt.Errorf("delete report: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return application.ErrReportNotFound
	}
	return nil
}

func (r *Repository) getOne(ctx context.Context, query string, args ...any) (domain.Report, error) {
	var raw rawReport
	err := r.pool.QueryRow(ctx, query, args...).Scan(&raw.id, &raw.submissionID, &raw.assignmentID, &raw.artifactID, &raw.status, &raw.details, &raw.createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Report{}, application.ErrReportNotFound
	}
	if err != nil {
		return domain.Report{}, fmt.Errorf("load report: %w", err)
	}
	return raw.restore()
}

func (r *Repository) list(ctx context.Context, query string, id int64) ([]domain.Report, error) {
	rows, err := r.pool.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer rows.Close()
	items := []domain.Report{}
	for rows.Next() {
		var raw rawReport
		if err := rows.Scan(&raw.id, &raw.submissionID, &raw.assignmentID, &raw.artifactID, &raw.status, &raw.details, &raw.createdAt); err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		report, err := raw.restore()
		if err != nil {
			return nil, err
		}
		items = append(items, report)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reports: %w", err)
	}
	return items, nil
}

type rawReport struct {
	id, submissionID, assignmentID, artifactID int64
	status                                     string
	details                                    []byte
	createdAt                                  time.Time
}

func (r rawReport) restore() (domain.Report, error) {
	var details []domain.Rule
	if err := json.Unmarshal(r.details, &details); err != nil {
		return domain.Report{}, fmt.Errorf("decode report details: %w", err)
	}
	return domain.RestoreReport(r.id, r.submissionID, r.assignmentID, r.artifactID, r.status, details, r.createdAt)
}
