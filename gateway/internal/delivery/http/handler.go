package httpdelivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"vyshbuild/gateway/internal/application"
)

const maxUploadBytes = 10 << 20

type Store interface {
	Proxy(context.Context, string, string, string, io.Reader) (*http.Response, error)
	GetSubmission(context.Context, int64) (application.Submission, error)
	FetchArtifact(context.Context, int64) (string, []byte, error)
}

type Build interface {
	Proxy(context.Context, string, string, string, io.Reader) (*http.Response, error)
	ListBySubmission(context.Context, int64) ([]application.Report, error)
}

type Handler struct {
	store   Store
	build   Build
	saga    *application.SubmissionSaga
	summary *application.SummaryService
}

func NewHandler(store Store, build Build, saga *application.SubmissionSaga, summary *application.SummaryService) http.Handler {
	h := &Handler{store: store, build: build, saga: saga, summary: summary}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /openapi.yaml", h.openapi)
	mux.HandleFunc("GET /docs/", swaggerUI)
	for _, route := range []string{"/students", "/students/{id}", "/assignments", "/assignments/{id}"} {
		path := route
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { h.proxyStore(w, r, path) })
	}
	mux.HandleFunc("POST /submissions", h.createSubmission)
	mux.HandleFunc("GET /submissions/{id}", h.getSubmission)
	mux.HandleFunc("GET /submissions/{id}/artifact", h.getArtifact)
	mux.HandleFunc("GET /submissions/{id}/report", h.getReport)
	mux.HandleFunc("GET /assignments/{id}/reports", h.assignmentSummary)
	mux.HandleFunc("GET /ui/assignments/{id}", h.assignmentSummaryHTML)
	mux.HandleFunc("GET /ui/submissions/{id}", h.reportHTML)
	return mux
}

func (h *Handler) proxyStore(w http.ResponseWriter, r *http.Request, route string) {
	path := route
	if strings.Contains(route, "{id}") {
		path = strings.ReplaceAll(route, "{id}", r.PathValue("id"))
	}
	response, err := h.store.Proxy(r.Context(), r.Method, path, r.Header.Get("Content-Type"), r.Body)
	if err != nil {
		writeDependencyError(w, err, "STORE", 0, "store_proxy")
		return
	}
	copyLimitedResponse(w, response, 4<<20)
}

func (h *Handler) createSubmission(w http.ResponseWriter, r *http.Request) {
	if !hasMediaType(r.Header.Get("Content-Type"), "multipart/form-data") {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be multipart/form-data")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, 413, "UPLOAD_TOO_LARGE", "Upload exceeds the configured limit")
		} else {
			writeError(w, 400, "INVALID_MULTIPART", "Could not parse multipart request")
		}
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	studentID, studentErr := strconv.ParseInt(r.FormValue("student_id"), 10, 64)
	assignmentID, assignmentErr := strconv.ParseInt(r.FormValue("assignment_id"), 10, 64)
	if studentErr != nil || studentID <= 0 || assignmentErr != nil || assignmentID <= 0 {
		writeError(w, 400, "INVALID_REQUEST", "student_id and assignment_id must be positive integers")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "INVALID_REQUEST", "file is required")
		return
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Could not read uploaded file")
		return
	}
	if len(content) > maxUploadBytes {
		writeError(w, 413, "UPLOAD_TOO_LARGE", "Upload exceeds the configured limit")
		return
	}
	filename := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	result, err := h.saga.Submit(r.Context(), studentID, assignmentID, filename, content)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	submission, err := h.store.GetSubmission(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, submission)
}

func (h *Handler) getArtifact(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	submission, err := h.store.GetSubmission(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	filename, content, err := h.store.FetchArtifact(r.Context(), submission.Artifact.ID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, bytes.NewReader(content))
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	reports, err := h.build.ListBySubmission(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	if len(reports) == 0 {
		writeError(w, 404, "NO_REPORT", "Report not found for this submission")
		return
	}
	writeJSON(w, http.StatusOK, reports[0])
}

func (h *Handler) assignmentSummary(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	summary, err := h.summary.Load(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) assignmentSummaryHTML(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	summary, err := h.summary.Load(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	const page = `<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>Сводка задания</title><style>
body{font:16px system-ui,sans-serif;max-width:1100px;margin:2rem auto;padding:0 1rem;color:#17212b;background:#f5f7fa}h1{margin-bottom:.25rem}.counts{display:flex;gap:.75rem;flex-wrap:wrap;margin:1.5rem 0}.count{background:white;border:1px solid #dce3eb;border-radius:10px;padding:.8rem 1rem;min-width:110px}.count strong{display:block;font-size:1.5rem}.passed{color:#176b3a}.failed{color:#a12727}.no-report{color:#805b00}table{width:100%;border-collapse:collapse;background:white}th,td{text-align:left;padding:.7rem;border-bottom:1px solid #e5e9ef}th{background:#edf1f6}a{color:#155db1}
</style></head><body><h1>{{.Assignment.Title}}</h1><p>{{.Assignment.Description}}</p><div class="counts"><div class="count">Всего<strong>{{.Counts.Total}}</strong></div><div class="count passed">PASSED<strong>{{.Counts.Passed}}</strong></div><div class="count failed">FAILED<strong>{{.Counts.Failed}}</strong></div><div class="count no-report">NO_REPORT<strong>{{.Counts.NoReport}}</strong></div></div><table><thead><tr><th>Студент</th><th>Файл</th><th>Дата</th><th>Результат</th></tr></thead><tbody>{{range .Submissions}}<tr><td>{{.Submission.StudentName}}</td><td>{{.Submission.Artifact.Filename}}</td><td>{{.Submission.CreatedAt}}</td><td>{{if .Report}}<a href="/ui/submissions/{{.Submission.ID}}" class="{{if eq .Status "PASSED"}}passed{{else}}failed{{end}}">{{.Status}}</a>{{else}}<span class="no-report">NO_REPORT</span>{{end}}</td></tr>{{else}}<tr><td colspan="4">Сдач пока нет</td></tr>{{end}}</tbody></table></body></html>`
	render(w, page, summary)
}

func (h *Handler) reportHTML(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	submission, err := h.store.GetSubmission(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	reports, err := h.build.ListBySubmission(r.Context(), id)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	if len(reports) == 0 {
		const missing = `<!doctype html><html lang="ru"><meta charset="utf-8"><title>Отчёт</title><body><h1>Сдача {{.ID}}</h1><p>Отчёт ещё не создан: <strong>NO_REPORT</strong></p></body></html>`
		render(w, missing, submission)
		return
	}
	const page = `<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>Отчёт по сдаче</title><style>body{font:16px system-ui,sans-serif;max-width:850px;margin:2rem auto;padding:0 1rem;color:#17212b;background:#f5f7fa}section{background:white;border:1px solid #dce3eb;border-radius:10px;padding:1rem;margin:1rem 0}.passed{color:#176b3a}.failed{color:#a12727}li{margin:.4rem 0}</style></head><body><h1>Отчёт по сдаче</h1><section><p>Сдача: {{.Submission.ID}}</p><p>Файл: {{.Submission.Artifact.Filename}}</p><p>Задание: {{.Submission.AssignmentID}}</p><p>Результат: <strong class="{{if .Report.Success}}passed{{else}}failed{{end}}">{{.Report.Status}}</strong></p></section><section><h2>Проверки</h2><ul>{{range .Report.Details}}<li>{{.Code}} — {{if .Passed}}пройдена{{else}}не пройдена{{end}}</li>{{else}}<li>Нет диагностик</li>{{end}}</ul></section></body></html>`
	render(w, page, struct {
		Submission application.Submission
		Report     application.Report
	}{submission, reports[0]})
}

func (h *Handler) openapi(w http.ResponseWriter, r *http.Request) {
	for _, candidate := range []string{"/app/docs/openapi/gateway.yaml", "docs/openapi/gateway.yaml"} {
		if _, err := os.Stat(candidate); err == nil {
			http.ServeFile(w, r, candidate)
			return
		}
	}
	http.NotFound(w, r)
}

func swaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><html><head><title>ВышBuild API</title><link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"></head><body><div id="swagger-ui"></div><script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script><script>SwaggerUIBundle({url:'/openapi.yaml',dom_id:'#swagger-ui'})</script></body></html>`)
}

func copyLimitedResponse(w http.ResponseWriter, response *http.Response, limit int64) {
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		writeError(w, 502, "DEPENDENCY_INVALID", "Dependency returned an invalid response")
		return
	}
	for _, key := range []string{"Content-Type", "Content-Disposition"} {
		if value := response.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
}

func parseID(w http.ResponseWriter, raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "INVALID_ID", "Invalid id")
		return 0, false
	}
	return id, true
}

func hasMediaType(value, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && mediaType == expected
}

func render(w http.ResponseWriter, source string, data any) {
	tmpl, err := template.New("page").Parse(source)
	if err != nil {
		writeError(w, 500, "TEMPLATE_ERROR", "Could not render page")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("gateway template rendering failed: %v", err)
	}
}

func writeApplicationError(w http.ResponseWriter, err error) {
	var apiErr *application.APIError
	if errors.As(err, &apiErr) {
		log.Printf("gateway request failed code=%s submission_id=%d stage=%s reason=%v", apiErr.Code, apiErr.SubmissionID, apiErr.Stage, apiErr.Kind)
		body := map[string]any{"code": apiErr.Code, "message": apiErr.Message}
		if apiErr.SubmissionID > 0 {
			body["submission_id"] = apiErr.SubmissionID
		}
		if apiErr.Stage != "" {
			body["stage"] = apiErr.Stage
		}
		writeJSON(w, apiErr.Status, body)
		return
	}
	log.Printf("gateway request failed: %v", err)
	writeDependencyError(w, err, "DEPENDENCY", 0, "request")
}

func writeDependencyError(w http.ResponseWriter, err error, component string, submissionID int64, stage string) {
	status, code, message := http.StatusServiceUnavailable, component+"_UNAVAILABLE", component+" service is unavailable"
	var networkErr net.Error
	if errors.As(err, &networkErr) && networkErr.Timeout() {
		status, code, message = http.StatusGatewayTimeout, "DEPENDENCY_TIMEOUT", component+" request timed out"
	}
	apiErr := &application.APIError{Status: status, Code: code, Message: message, SubmissionID: submissionID, Stage: stage}
	writeApplicationError(w, apiErr)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}
