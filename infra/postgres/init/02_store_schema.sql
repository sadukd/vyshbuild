\connect store_db
SET ROLE store_user;
CREATE TABLE students (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name TEXT NOT NULL CHECK (length(trim(name)) > 0), created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE assignments (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, title TEXT NOT NULL CHECK (length(trim(title)) > 0), description TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE submissions (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, student_id BIGINT NOT NULL REFERENCES students(id), assignment_id BIGINT NOT NULL REFERENCES assignments(id), created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX submissions_assignment_idx ON submissions(assignment_id);
CREATE INDEX submissions_student_idx ON submissions(student_id);
CREATE TABLE artifacts (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, submission_id BIGINT UNIQUE NOT NULL REFERENCES submissions(id) ON DELETE CASCADE, filename TEXT NOT NULL, storage_key TEXT UNIQUE NOT NULL, size_bytes BIGINT NOT NULL CHECK(size_bytes >= 0), created_at TIMESTAMPTZ NOT NULL DEFAULT now());
