package analyzer

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestAnalyzeSourceAndInvalidFiles(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"main.go", []byte("package main"), "PASSED"},
		{"empty.go", nil, "FAILED"},
		{"notes.txt", []byte("text"), "FAILED"},
		{"broken.zip", []byte("not a zip"), "FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := "PASSED"
			for _, rule := range Analyze(tt.name, tt.data) {
				if !rule.Passed() {
					status = "FAILED"
				}
			}
			if status != tt.want {
				t.Fatalf("got %s, want %s", status, tt.want)
			}
		})
	}
}

func TestAnalyzeZipRequiresNonemptySource(t *testing.T) {
	data := makeZIP(t, "src/main.go", "package main")
	status := "PASSED"
	for _, rule := range Analyze("submission.zip", data) {
		if !rule.Passed() {
			status = "FAILED"
		}
	}
	if status != "PASSED" {
		t.Fatalf("valid ZIP status = %s", status)
	}
}

func TestAnalyzeRejectsUnsafeZIPPaths(t *testing.T) {
	for _, name := range []string{"../main.go", "src/../../main.go", "src/..", `C:\src\main.go`} {
		t.Run(name, func(t *testing.T) {
			rules := Analyze("submission.zip", makeZIP(t, name, "package main"))
			if rules[1].Passed() || rules[2].Passed() {
				t.Fatalf("unsafe archive path %q was accepted: %#v", name, rules)
			}
		})
	}
}

func makeZIP(t *testing.T, name, contents string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	file, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
