package domain

import (
	"encoding/json"
	"errors"
	"time"
)

const (
	StatusPassed = "PASSED"
	StatusFailed = "FAILED"
)

var ErrInvalidReport = errors.New("invalid build report")

type Rule struct {
	code   string
	passed bool
}

func NewRule(code string, passed bool) Rule { return Rule{code: code, passed: passed} }
func (r Rule) Code() string                 { return r.code }
func (r Rule) Passed() bool                 { return r.passed }

func (r Rule) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Code   string `json:"code"`
		Passed bool   `json:"passed"`
	}{Code: r.code, Passed: r.passed})
}

func (r *Rule) UnmarshalJSON(data []byte) error {
	var dto struct {
		Code   string `json:"code"`
		Passed bool   `json:"passed"`
	}
	if err := json.Unmarshal(data, &dto); err != nil {
		return err
	}
	r.code, r.passed = dto.Code, dto.Passed
	return nil
}

type Report struct {
	id           int64
	submissionID int64
	assignmentID int64
	artifactID   int64
	status       string
	details      []Rule
	createdAt    time.Time
}

func (r Report) ID() int64            { return r.id }
func (r Report) SubmissionID() int64  { return r.submissionID }
func (r Report) AssignmentID() int64  { return r.assignmentID }
func (r Report) ArtifactID() int64    { return r.artifactID }
func (r Report) Status() string       { return r.status }
func (r Report) Success() bool        { return r.status == StatusPassed }
func (r Report) CreatedAt() time.Time { return r.createdAt }
func (r Report) Details() []Rule      { return append([]Rule(nil), r.details...) }

func NewReport(s, a, f int64, rules []Rule) (Report, error) {
	if s <= 0 || a <= 0 || f <= 0 || len(rules) == 0 {
		return Report{}, ErrInvalidReport
	}
	status := StatusPassed
	for _, r := range rules {
		if r.code == "" {
			return Report{}, ErrInvalidReport
		}
		if !r.passed {
			status = StatusFailed
			break
		}
	}
	return Report{submissionID: s, assignmentID: a, artifactID: f, status: status, details: append([]Rule(nil), rules...)}, nil
}

func RestoreReport(id int64, submissionID, assignmentID, artifactID int64, status string, details []Rule, createdAt time.Time) (Report, error) {
	report, err := NewReport(submissionID, assignmentID, artifactID, details)
	if err != nil || id <= 0 || (status != StatusPassed && status != StatusFailed) || report.status != status {
		return Report{}, ErrInvalidReport
	}
	report.id = id
	report.createdAt = createdAt
	return report, nil
}
