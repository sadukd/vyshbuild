package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"vyshbuild/gateway/internal/application"
)

type StoreClient struct {
	baseURL string
	client  *http.Client
}

type BuildClient struct {
	baseURL string
	client  *http.Client
}

func NewStoreClient(baseURL string) *StoreClient {
	return &StoreClient{baseURL: strings.TrimRight(baseURL, "/"), client: newHTTPClient(25 * time.Second)}
}
func NewBuildClient(baseURL string) *BuildClient {
	return &BuildClient{baseURL: strings.TrimRight(baseURL, "/"), client: newHTTPClient(25 * time.Second)}
}

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (c *StoreClient) Proxy(ctx context.Context, method, path, contentType string, body io.Reader) (*http.Response, error) {
	return do(c.client, ctx, method, c.baseURL+path, contentType, body)
}

func (c *BuildClient) Proxy(ctx context.Context, method, path, contentType string, body io.Reader) (*http.Response, error) {
	return do(c.client, ctx, method, c.baseURL+path, contentType, body)
}

func (c *StoreClient) CreateSubmission(ctx context.Context, studentID, assignmentID int64, filename string, content []byte) (application.Submission, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("student_id", strconv.FormatInt(studentID, 10)); err != nil {
		return application.Submission{}, apiErr(500, "INTERNAL_ERROR", "Could not prepare submission", 0, "store_request", err)
	}
	if err := form.WriteField("assignment_id", strconv.FormatInt(assignmentID, 10)); err != nil {
		return application.Submission{}, apiErr(500, "INTERNAL_ERROR", "Could not prepare submission", 0, "store_request", err)
	}
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		return application.Submission{}, apiErr(400, "INVALID_REQUEST", "Could not prepare upload", 0, "store_request", err)
	}
	if _, err := part.Write(content); err != nil {
		return application.Submission{}, apiErr(400, "INVALID_REQUEST", "Could not read upload", 0, "store_request", err)
	}
	if err := form.Close(); err != nil {
		return application.Submission{}, apiErr(400, "INVALID_REQUEST", "Could not finish upload", 0, "store_request", err)
	}
	response, err := do(c.client, ctx, http.MethodPost, c.baseURL+"/submissions", form.FormDataContentType(), &body)
	if err != nil {
		return application.Submission{}, unknownRequestError(err, "STORE", 0, "store_create_submission")
	}
	defer response.Body.Close()
	responseBody, err := readBody(response.Body, 1<<20)
	if err != nil {
		return application.Submission{}, apiErr(502, "STORE_OUTCOME_UNKNOWN", "Store response was incomplete; submission may have been created", 0, "store_response", application.ErrUnknownOutcome)
	}
	if response.StatusCode != http.StatusCreated {
		return application.Submission{}, storeResponseError(response.StatusCode, responseBody)
	}
	var submission application.Submission
	if err := decodeOne(responseBody, &submission); err != nil || submission.ID <= 0 {
		return application.Submission{}, apiErr(502, "STORE_OUTCOME_UNKNOWN", "Store created a submission but its response was invalid", 0, "store_response", application.ErrUnknownOutcome)
	}
	return submission, nil
}

func (c *StoreClient) DeleteSubmission(ctx context.Context, id int64) error {
	response, err := do(c.client, ctx, http.MethodDelete, fmt.Sprintf("%s/submissions/%d", c.baseURL, id), "", nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("Store did not confirm submission deletion: HTTP %d", response.StatusCode)
	}
	return nil
}

func (c *StoreClient) GetSubmission(ctx context.Context, id int64) (application.Submission, error) {
	var result application.Submission
	err := c.getJSON(ctx, fmt.Sprintf("/submissions/%d", id), &result)
	return result, err
}

func (c *StoreClient) GetAssignment(ctx context.Context, id int64) (application.Assignment, error) {
	var result application.Assignment
	err := c.getJSON(ctx, fmt.Sprintf("/assignments/%d", id), &result)
	return result, err
}

func (c *StoreClient) ListAssignmentSubmissions(ctx context.Context, id int64) ([]application.SubmissionWithStudent, error) {
	var result []application.SubmissionWithStudent
	err := c.getJSON(ctx, fmt.Sprintf("/assignments/%d/submissions", id), &result)
	return result, err
}

func (c *StoreClient) FetchArtifact(ctx context.Context, id int64) (string, []byte, error) {
	response, err := do(c.client, ctx, http.MethodGet, fmt.Sprintf("%s/artifacts/%d", c.baseURL, id), "", nil)
	if err != nil {
		return "", nil, networkAPIError(err, "STORE", 0, "store_artifact")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", nil, apiErr(502, "STORE_RESPONSE_INVALID", "Store did not return the artifact", 0, "store_artifact", application.ErrInvalidDependency)
	}
	data, err := readBody(response.Body, 10<<20)
	if err != nil {
		return "", nil, apiErr(502, "ARTIFACT_READ_FAILED", "Could not read Store artifact", 0, "store_artifact", err)
	}
	filename := "artifact"
	if _, params, parseErr := mime.ParseMediaType(response.Header.Get("Content-Disposition")); parseErr == nil && params["filename"] != "" {
		filename = params["filename"]
	}
	return filename, data, nil
}

func (c *StoreClient) getJSON(ctx context.Context, path string, target any) error {
	response, err := do(c.client, ctx, http.MethodGet, c.baseURL+path, "", nil)
	if err != nil {
		return networkAPIError(err, "STORE", 0, "store_read")
	}
	defer response.Body.Close()
	body, err := readBody(response.Body, 2<<20)
	if err != nil {
		return apiErr(502, "DEPENDENCY_INVALID", "Store returned an invalid response", 0, "store_read", application.ErrInvalidDependency)
	}
	if response.StatusCode != http.StatusOK {
		return dependencyResponseError("Store", response.StatusCode, body, 0, "store_read")
	}
	if err := decodeOne(body, target); err != nil {
		return apiErr(502, "DEPENDENCY_INVALID", "Store returned an invalid response", 0, "store_read", application.ErrInvalidDependency)
	}
	return nil
}

func (c *BuildClient) CreateReport(ctx context.Context, submissionID, assignmentID, artifactID int64) (application.Report, error) {
	payload, _ := json.Marshal(map[string]int64{"submission_id": submissionID, "assignment_id": assignmentID, "artifact_id": artifactID})
	response, err := do(c.client, ctx, http.MethodPost, c.baseURL+"/reports", "application/json", bytes.NewReader(payload))
	if err != nil {
		return application.Report{}, unknownRequestError(err, "BUILD", submissionID, "build_create_report")
	}
	defer response.Body.Close()
	body, err := readBody(response.Body, 1<<20)
	if err != nil {
		return application.Report{}, apiErr(502, "BUILD_OUTCOME_UNKNOWN", "Build response was incomplete; report may have been created", submissionID, "build_create_report", application.ErrUnknownOutcome)
	}
	if response.StatusCode != http.StatusCreated {
		return application.Report{}, buildResponseError(response.StatusCode, body, submissionID)
	}
	var report application.Report
	if err := decodeOne(body, &report); err != nil {
		return application.Report{}, apiErr(502, "BUILD_OUTCOME_UNKNOWN", "Build response was invalid; report may have been created", submissionID, "build_create_report", application.ErrUnknownOutcome)
	}
	return report, nil
}

func (c *BuildClient) DeleteReport(ctx context.Context, id int64) error {
	response, err := do(c.client, ctx, http.MethodDelete, fmt.Sprintf("%s/reports/%d", c.baseURL, id), "", nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("Build did not confirm report deletion: HTTP %d", response.StatusCode)
	}
	return nil
}

func (c *BuildClient) ListBySubmission(ctx context.Context, id int64) ([]application.Report, error) {
	return c.list(ctx, "submission_id", id)
}

func (c *BuildClient) ListByAssignment(ctx context.Context, id int64) ([]application.Report, error) {
	return c.list(ctx, "assignment_id", id)
}

func (c *BuildClient) list(ctx context.Context, filter string, id int64) ([]application.Report, error) {
	path := "/reports?" + url.Values{filter: []string{strconv.FormatInt(id, 10)}}.Encode()
	response, err := do(c.client, ctx, http.MethodGet, c.baseURL+path, "", nil)
	if err != nil {
		return nil, networkAPIError(err, "BUILD", 0, "build_list_reports")
	}
	defer response.Body.Close()
	body, err := readBody(response.Body, 4<<20)
	if err != nil {
		return nil, apiErr(502, "DEPENDENCY_INVALID", "Build returned an invalid response", 0, "build_list_reports", application.ErrInvalidDependency)
	}
	if response.StatusCode != http.StatusOK {
		return nil, dependencyResponseError("Build", response.StatusCode, body, 0, "build_list_reports")
	}
	var reports []application.Report
	if err := decodeOne(body, &reports); err != nil {
		return nil, apiErr(502, "DEPENDENCY_INVALID", "Build returned an invalid response", 0, "build_list_reports", application.ErrInvalidDependency)
	}
	return reports, nil
}

func do(client *http.Client, ctx context.Context, method, target, contentType string, body io.Reader) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	return client.Do(request)
}

func readBody(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("response body could not be read within limit")
	}
	return data, nil
}

func decodeOne(body []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("response contains multiple JSON values")
	}
	return nil
}

func storeResponseError(status int, body []byte) error {
	return dependencyResponseError("Store", status, body, 0, "store_create_submission")
}

func buildResponseError(status int, body []byte, submissionID int64) error {
	var payload struct{ Code, Message string }
	_ = json.Unmarshal(body, &payload)
	if confirmsNoReport(payload.Code) {
		return apiErr(status, payload.Code, publicMessage(payload.Message, "Build could not create a report"), submissionID, "build_create_report", application.ErrKnownNoReport)
	}
	return apiErr(502, "BUILD_OUTCOME_UNKNOWN", "Build response does not confirm whether a report was created", submissionID, "build_create_report", application.ErrUnknownOutcome)
}

func confirmsNoReport(code string) bool {
	switch code {
	case "UNSUPPORTED_MEDIA_TYPE", "INVALID_REQUEST", "STORE_ERROR", "STORE_UNAVAILABLE", "STORE_TIMEOUT", "STORE_RESPONSE_INVALID", "ARTIFACT_READ_FAILED", "INVALID_REPORT", "REPORT_SAVE_FAILED":
		return true
	default:
		return false
	}
}

func dependencyResponseError(component string, status int, body []byte, submissionID int64, stage string) error {
	var payload struct{ Code, Message string }
	_ = json.Unmarshal(body, &payload)
	if payload.Code == "COMMIT_OUTCOME_UNKNOWN" || payload.Code == "REPORT_OUTCOME_UNKNOWN" {
		return apiErr(502, component+"_OUTCOME_UNKNOWN", component+" operation outcome is unknown", submissionID, stage, application.ErrUnknownOutcome)
	}
	if payload.Code == "" {
		payload.Code = "DEPENDENCY_ERROR"
	}
	return apiErr(status, payload.Code, publicMessage(payload.Message, component+" request failed"), submissionID, stage, nil)
}

func unknownRequestError(err error, component string, submissionID int64, stage string) error {
	return networkAPIError(err, component, submissionID, stage)
}

func networkAPIError(err error, component string, submissionID int64, stage string) error {
	var networkErr net.Error
	if errors.As(err, &networkErr) && networkErr.Timeout() {
		return apiErr(504, component+"_OUTCOME_UNKNOWN", component+" response timed out; operation outcome is unknown", submissionID, stage, application.ErrUnknownOutcome)
	}
	return apiErr(503, component+"_OUTCOME_UNKNOWN", component+" response was lost; operation outcome is unknown", submissionID, stage, application.ErrUnknownOutcome)
}

func apiErr(status int, code, message string, submissionID int64, stage string, kind error) *application.APIError {
	return &application.APIError{Status: status, Code: code, Message: message, SubmissionID: submissionID, Stage: stage, Kind: kind}
}

func publicMessage(message, fallback string) string {
	if strings.TrimSpace(message) == "" {
		return fallback
	}
	return message
}
