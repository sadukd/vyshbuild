package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalid = errors.New("invalid domain value")

type Student struct {
	id        int64
	name      string
	createdAt time.Time
}

func NewStudent(name string) (Student, error) {
	if strings.TrimSpace(name) == "" {
		return Student{}, ErrInvalid
	}
	return Student{name: name}, nil
}
func RestoreStudent(id int64, name string, createdAt time.Time) (Student, error) {
	if id <= 0 || strings.TrimSpace(name) == "" || createdAt.IsZero() {
		return Student{}, ErrInvalid
	}
	return Student{id: id, name: name, createdAt: createdAt}, nil
}
func (s Student) ID() int64            { return s.id }
func (s Student) Name() string         { return s.name }
func (s Student) CreatedAt() time.Time { return s.createdAt }

type Assignment struct {
	id                 int64
	title, description string
	createdAt          time.Time
}

func NewAssignment(title, description string) (Assignment, error) {
	if strings.TrimSpace(title) == "" {
		return Assignment{}, ErrInvalid
	}
	return Assignment{title: title, description: description}, nil
}
func RestoreAssignment(id int64, title, description string, createdAt time.Time) (Assignment, error) {
	if id <= 0 || strings.TrimSpace(title) == "" || createdAt.IsZero() {
		return Assignment{}, ErrInvalid
	}
	return Assignment{id: id, title: title, description: description, createdAt: createdAt}, nil
}
func (a Assignment) ID() int64            { return a.id }
func (a Assignment) Title() string        { return a.title }
func (a Assignment) Description() string  { return a.description }
func (a Assignment) CreatedAt() time.Time { return a.createdAt }

type Artifact struct {
	id                   int64
	filename, storageKey string
	sizeBytes            int64
}

func NewArtifact(filename string, sizeBytes int64) (Artifact, error) {
	if strings.TrimSpace(filename) == "" || sizeBytes < 0 {
		return Artifact{}, ErrInvalid
	}
	return Artifact{filename: filename, sizeBytes: sizeBytes}, nil
}
func RestoreArtifact(id int64, filename, storageKey string, sizeBytes int64) (Artifact, error) {
	if id <= 0 || strings.TrimSpace(filename) == "" || !safeStorageKey(storageKey) || sizeBytes < 0 {
		return Artifact{}, ErrInvalid
	}
	return Artifact{id: id, filename: filename, storageKey: storageKey, sizeBytes: sizeBytes}, nil
}
func (a Artifact) WithStorageKey(key string) (Artifact, error) {
	if !safeStorageKey(key) {
		return Artifact{}, ErrInvalid
	}
	a.storageKey = key
	return a, nil
}
func (a Artifact) ID() int64          { return a.id }
func (a Artifact) Filename() string   { return a.filename }
func (a Artifact) StorageKey() string { return a.storageKey }
func (a Artifact) SizeBytes() int64   { return a.sizeBytes }

type Submission struct {
	id, studentID, assignmentID int64
	createdAt                   time.Time
	artifact                    Artifact
}

func NewSubmission(studentID, assignmentID int64, artifact Artifact) (Submission, error) {
	if studentID <= 0 || assignmentID <= 0 || strings.TrimSpace(artifact.filename) == "" || artifact.sizeBytes < 0 {
		return Submission{}, ErrInvalid
	}
	return Submission{studentID: studentID, assignmentID: assignmentID, artifact: artifact}, nil
}
func RestoreSubmission(id, studentID, assignmentID int64, createdAt time.Time, artifact Artifact) (Submission, error) {
	if id <= 0 || studentID <= 0 || assignmentID <= 0 || createdAt.IsZero() || artifact.id <= 0 {
		return Submission{}, ErrInvalid
	}
	return Submission{id: id, studentID: studentID, assignmentID: assignmentID, createdAt: createdAt, artifact: artifact}, nil
}
func (s Submission) ID() int64            { return s.id }
func (s Submission) StudentID() int64     { return s.studentID }
func (s Submission) AssignmentID() int64  { return s.assignmentID }
func (s Submission) CreatedAt() time.Time { return s.createdAt }
func (s Submission) Artifact() Artifact   { return s.artifact }

func safeStorageKey(key string) bool {
	return strings.HasPrefix(key, "artifact-") && len(key) > len("artifact-") && !strings.ContainsAny(key, `/\\`) && key != "." && key != ".."
}
