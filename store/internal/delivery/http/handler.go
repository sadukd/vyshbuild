package httpdelivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"vyshbuild/store/internal/application"
	"vyshbuild/store/internal/domain"
)

type Service interface {
	CreateStudent(context.Context, string) (domain.Student, error)
	ListStudents(context.Context) ([]domain.Student, error)
	GetStudent(context.Context, int64) (domain.Student, error)
	CreateAssignment(context.Context, string, string) (domain.Assignment, error)
	ListAssignments(context.Context) ([]domain.Assignment, error)
	GetAssignment(context.Context, int64) (domain.Assignment, error)
	CreateSubmission(context.Context, int64, int64, string, io.Reader) (domain.Submission, error)
	GetSubmission(context.Context, int64) (domain.Submission, error)
	DeleteSubmission(context.Context, int64) error
	GetArtifact(context.Context, int64) (string, io.ReadCloser, error)
	ListAssignmentSubmissions(context.Context, int64) ([]application.SubmissionView, error)
}

type Handler struct {
	service   Service
	maxUpload int64
}

type studentDTO struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}
type assignmentDTO struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}
type artifactDTO struct {
	ID        int64  `json:"id"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
}
type submissionDTO struct {
	ID           int64       `json:"id"`
	StudentID    int64       `json:"student_id"`
	AssignmentID int64       `json:"assignment_id"`
	CreatedAt    time.Time   `json:"created_at"`
	Artifact     artifactDTO `json:"artifact"`
}

func studentToDTO(value domain.Student) studentDTO {
	return studentDTO{ID: value.ID(), Name: value.Name(), CreatedAt: value.CreatedAt()}
}
func assignmentToDTO(value domain.Assignment) assignmentDTO {
	return assignmentDTO{ID: value.ID(), Title: value.Title(), Description: value.Description(), CreatedAt: value.CreatedAt()}
}
func artifactToDTO(value domain.Artifact) artifactDTO {
	return artifactDTO{ID: value.ID(), Filename: value.Filename(), SizeBytes: value.SizeBytes()}
}
func submissionToDTO(value domain.Submission) submissionDTO {
	return submissionDTO{ID: value.ID(), StudentID: value.StudentID(), AssignmentID: value.AssignmentID(), CreatedAt: value.CreatedAt(), Artifact: artifactToDTO(value.Artifact())}
}

func NewHandler(service Service, maxUpload int64) http.Handler {
	h := &Handler{service: service, maxUpload: maxUpload}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("/students", h.students)
	mux.HandleFunc("GET /students/{id}", h.getStudent)
	mux.HandleFunc("/assignments", h.assignments)
	mux.HandleFunc("GET /assignments/{id}", h.getAssignment)
	mux.HandleFunc("POST /submissions", h.createSubmission)
	mux.HandleFunc("GET /submissions/{id}", h.getSubmission)
	mux.HandleFunc("DELETE /submissions/{id}", h.deleteSubmission)
	mux.HandleFunc("GET /artifacts/{id}", h.getArtifact)
	mux.HandleFunc("GET /assignments/{id}/submissions", h.listAssignmentSubmissions)
	return mux
}

func (h *Handler) students(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		if !hasMediaType(r.Header.Get("Content-Type"), "application/json") {
			writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
			return
		}
		var input struct {
			Name string `json:"name"`
		}
		if decodeJSON(w, r, &input) != nil {
			writeError(w, 400, "INVALID_REQUEST", "A non-empty name is required")
			return
		}
		student, err := h.service.CreateStudent(r.Context(), input.Name)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, 201, studentToDTO(student))
	case http.MethodGet:
		students, err := h.service.ListStudents(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		response := make([]studentDTO, 0, len(students))
		for _, student := range students {
			response = append(response, studentToDTO(student))
		}
		writeJSON(w, 200, response)
	default:
		methodNotAllowed(w, "GET, POST")
	}
}

func (h *Handler) assignments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		if !hasMediaType(r.Header.Get("Content-Type"), "application/json") {
			writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
			return
		}
		var input struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		if decodeJSON(w, r, &input) != nil {
			writeError(w, 400, "INVALID_REQUEST", "A non-empty title is required")
			return
		}
		assignment, err := h.service.CreateAssignment(r.Context(), input.Title, input.Description)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, 201, assignmentToDTO(assignment))
	case http.MethodGet:
		assignments, err := h.service.ListAssignments(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		response := make([]assignmentDTO, 0, len(assignments))
		for _, assignment := range assignments {
			response = append(response, assignmentToDTO(assignment))
		}
		writeJSON(w, 200, response)
	default:
		methodNotAllowed(w, "GET, POST")
	}
}

func (h *Handler) getStudent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	student, err := h.service.GetStudent(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, studentToDTO(student))
}

func (h *Handler) getAssignment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	assignment, err := h.service.GetAssignment(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, assignmentToDTO(assignment))
}

func (h *Handler) createSubmission(w http.ResponseWriter, r *http.Request) {
	if !hasMediaType(r.Header.Get("Content-Type"), "multipart/form-data") {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be multipart/form-data")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUpload+(1<<20))
	parseErr := r.ParseMultipartForm(h.maxUpload)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(parseErr, &tooLarge) {
			writeError(w, 413, "UPLOAD_TOO_LARGE", "Upload exceeds the configured limit")
		} else {
			writeError(w, 400, "INVALID_MULTIPART", "Could not parse multipart request")
		}
		return
	}
	studentID, studentErr := strconv.ParseInt(r.FormValue("student_id"), 10, 64)
	assignmentID, assignmentErr := strconv.ParseInt(r.FormValue("assignment_id"), 10, 64)
	file, header, fileErr := r.FormFile("file")
	if fileErr != nil || studentErr != nil || studentID <= 0 || assignmentErr != nil || assignmentID <= 0 || strings.TrimSpace(header.Filename) == "" {
		if file != nil {
			_ = file.Close()
		}
		writeError(w, 400, "INVALID_REQUEST", "student_id, assignment_id and file are required")
		return
	}
	defer file.Close()
	filename := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	submission, err := h.service.CreateSubmission(r.Context(), studentID, assignmentID, filename, file)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 201, submissionToDTO(submission))
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	submission, err := h.service.GetSubmission(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, submissionToDTO(submission))
}

func (h *Handler) deleteSubmission(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.service.DeleteSubmission(r.Context(), id); err != nil {
		writeAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getArtifact(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	filename, file, err := h.service.GetArtifact(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(filename)}))
	w.Header().Set("Content-Type", "application/octet-stream")
	if _, err := io.Copy(w, file); err != nil {
		// The response may already be partially sent; keep transport errors out of the body.
		return
	}
}

func (h *Handler) listAssignmentSubmissions(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	items, err := h.service.ListAssignmentSubmissions(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	type rowDTO struct {
		ID           int64       `json:"id"`
		StudentID    int64       `json:"student_id"`
		StudentName  string      `json:"student_name"`
		AssignmentID int64       `json:"assignment_id"`
		CreatedAt    time.Time   `json:"created_at"`
		Artifact     artifactDTO `json:"artifact"`
	}
	response := make([]rowDTO, 0, len(items))
	for _, item := range items {
		submission := item.Submission
		response = append(response, rowDTO{ID: submission.ID(), StudentID: submission.StudentID(), StudentName: item.StudentName, AssignmentID: submission.AssignmentID(), CreatedAt: submission.CreatedAt(), Artifact: artifactToDTO(submission.Artifact())})
	}
	writeJSON(w, 200, response)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("request must contain one JSON value")
	}
	return nil
}

func parseID(w http.ResponseWriter, raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "INVALID_ID", "Invalid id")
		return 0, false
	}
	return id, true
}

func writeAppError(w http.ResponseWriter, err error) {
	log.Printf("store request failed: %v", err)
	switch {
	case errors.Is(err, domain.ErrInvalid), errors.Is(err, application.ErrInvalid):
		writeError(w, 400, "INVALID_REQUEST", "Request data is invalid")
	case errors.Is(err, application.ErrTooLarge):
		writeError(w, 413, "UPLOAD_TOO_LARGE", "Upload exceeds the configured limit")
	case errors.Is(err, application.ErrNotFound):
		writeError(w, 404, "NOT_FOUND", "Requested entity was not found")
	case errors.Is(err, application.ErrCommitUnknown):
		writeError(w, 500, "COMMIT_OUTCOME_UNKNOWN", "Submission result is unknown")
	case errors.Is(err, application.ErrCompensation):
		writeError(w, 500, "COMPENSATION_FAILED", "A required artifact cleanup step could not be confirmed")
	default:
		writeError(w, 500, "INTERNAL_ERROR", "Request failed")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func hasMediaType(value, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && mediaType == expected
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
}
