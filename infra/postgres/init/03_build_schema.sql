\connect build_db
SET ROLE build_user;
CREATE TABLE build_reports (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, submission_id BIGINT NOT NULL, assignment_id BIGINT NOT NULL, artifact_id BIGINT NOT NULL, status TEXT NOT NULL CHECK(status IN ('PASSED','FAILED')), details JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX build_reports_submission_idx ON build_reports(submission_id, created_at DESC, id DESC);
CREATE INDEX build_reports_assignment_idx ON build_reports(assignment_id);
