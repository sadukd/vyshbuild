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
	"strconv"
	"time"

	"vyshbuild/build/internal/application"
	"vyshbuild/build/internal/domain"
)

type Service interface {
	CreateReport(context.Context, int64, int64, int64) (domain.Report, error)
	GetReport(context.Context, int64) (domain.Report, error)
	ListBySubmission(context.Context, int64) ([]domain.Report, error)
	ListByAssignment(context.Context, int64) ([]domain.Report, error)
	DeleteReport(context.Context, int64) error
}

type Handler struct{ service Service }

func NewHandler(service Service) http.Handler {
	h := &Handler{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /reports", h.createReport)
	mux.HandleFunc("GET /reports", h.listReports)
	mux.HandleFunc("GET /reports/{id}", h.getReport)
	mux.HandleFunc("DELETE /reports/{id}", h.deleteReport)
	return mux
}

type reportDTO struct {
	ID           int64     `json:"id"`
	SubmissionID int64     `json:"submission_id"`
	AssignmentID int64     `json:"assignment_id"`
	ArtifactID   int64     `json:"artifact_id"`
	Status       string    `json:"status"`
	Success      bool      `json:"success"`
	Details      []ruleDTO `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
}

type ruleDTO struct {
	Code   string `json:"code"`
	Passed bool   `json:"passed"`
}

func toDTO(report domain.Report) reportDTO {
	rules := report.Details()
	details := make([]ruleDTO, 0, len(rules))
	for _, rule := range rules {
		details = append(details, ruleDTO{Code: rule.Code(), Passed: rule.Passed()})
	}
	return reportDTO{ID: report.ID(), SubmissionID: report.SubmissionID(), AssignmentID: report.AssignmentID(), ArtifactID: report.ArtifactID(), Status: report.Status(), Success: report.Success(), Details: details, CreatedAt: report.CreatedAt()}
}

func (h *Handler) createReport(w http.ResponseWriter, r *http.Request) {
	if !hasMediaType(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
		return
	}
	var input struct {
		SubmissionID int64 `json:"submission_id"`
		AssignmentID int64 `json:"assignment_id"`
		ArtifactID   int64 `json:"artifact_id"`
	}
	if decodeJSON(w, r, &input) != nil || input.SubmissionID <= 0 || input.AssignmentID <= 0 || input.ArtifactID <= 0 {
		writeError(w, 400, "INVALID_REQUEST", "Valid identifiers are required")
		return
	}
	report, err := h.service.CreateReport(r.Context(), input.SubmissionID, input.AssignmentID, input.ArtifactID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, 201, toDTO(report))
}

func (h *Handler) listReports(w http.ResponseWriter, r *http.Request) {
	submissionRaw := r.URL.Query().Get("submission_id")
	assignmentRaw := r.URL.Query().Get("assignment_id")
	if (submissionRaw == "") == (assignmentRaw == "") {
		writeError(w, 400, "INVALID_QUERY", "Provide exactly one of submission_id or assignment_id")
		return
	}
	var reports []domain.Report
	var err error
	if submissionRaw != "" {
		id, ok := parseQueryID(w, submissionRaw)
		if !ok {
			return
		}
		reports, err = h.service.ListBySubmission(r.Context(), id)
	} else {
		id, ok := parseQueryID(w, assignmentRaw)
		if !ok {
			return
		}
		reports, err = h.service.ListByAssignment(r.Context(), id)
	}
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	out := make([]reportDTO, 0, len(reports))
	for _, report := range reports {
		out = append(out, toDTO(report))
	}
	writeJSON(w, 200, out)
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(w, r.PathValue("id"))
	if !ok {
		return
	}
	report, err := h.service.GetReport(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, 200, toDTO(report))
}

func (h *Handler) deleteReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.service.DeleteReport(r.Context(), id); err != nil {
		writeApplicationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func parsePathID(w http.ResponseWriter, raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "INVALID_ID", "Invalid id")
		return 0, false
	}
	return id, true
}

func parseQueryID(w http.ResponseWriter, raw string) (int64, bool) {
	return parsePathID(w, raw)
}

func writeApplicationError(w http.ResponseWriter, err error) {
	log.Printf("build request failed: %v", err)
	switch {
	case errors.Is(err, application.ErrInvalidRequest):
		writeError(w, 400, "INVALID_REQUEST", "Valid identifiers are required")
	case errors.Is(err, application.ErrStoreUnavailable):
		writeError(w, 503, "STORE_UNAVAILABLE", "Store service is unavailable")
	case errors.Is(err, application.ErrStoreTimeout):
		writeError(w, 504, "STORE_TIMEOUT", "Store request timed out")
	case errors.Is(err, application.ErrArtifactUnavailable):
		writeError(w, 502, "STORE_RESPONSE_INVALID", "Store did not return a readable artifact")
	case errors.Is(err, application.ErrArtifactTooLarge):
		writeError(w, 502, "ARTIFACT_READ_FAILED", "Artifact exceeds the analysis limit")
	case errors.Is(err, application.ErrReportNotFound):
		writeError(w, 404, "NOT_FOUND", "Report not found")
	case errors.Is(err, application.ErrCommitUnknown):
		writeError(w, 500, "REPORT_OUTCOME_UNKNOWN", "Report creation outcome is unknown")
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
