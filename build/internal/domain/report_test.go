package domain

import "testing"

func TestNewReportStatusFollowsRules(t *testing.T) {
	tests := []struct {
		name  string
		rules []Rule
		want  string
	}{
		{"all pass", []Rule{NewRule("NON_EMPTY", true)}, "PASSED"},
		{"one failure", []Rule{NewRule("NON_EMPTY", true), NewRule("EXTENSION", false)}, "FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewReport(1, 2, 3, tt.rules)
			if err != nil {
				t.Fatalf("NewReport returned error: %v", err)
			}
			if got.Status() != tt.want || got.Success() != (tt.want == "PASSED") {
				t.Fatalf("got status=%s success=%v", got.Status(), got.Success())
			}
		})
	}
}

func TestNewReportRejectsInvalidReferencesAndRules(t *testing.T) {
	for _, tc := range []struct {
		submissionID, assignmentID, artifactID int64
		rules                                  []Rule
	}{
		{0, 2, 3, []Rule{NewRule("NON_EMPTY", true)}},
		{1, 0, 3, []Rule{NewRule("NON_EMPTY", true)}},
		{1, 2, 0, []Rule{NewRule("NON_EMPTY", true)}},
		{1, 2, 3, nil},
		{1, 2, 3, []Rule{NewRule("", true)}},
	} {
		if _, err := NewReport(tc.submissionID, tc.assignmentID, tc.artifactID, tc.rules); err == nil {
			t.Errorf("NewReport(%d, %d, %d, %#v) accepted invalid data", tc.submissionID, tc.assignmentID, tc.artifactID, tc.rules)
		}
	}
}
