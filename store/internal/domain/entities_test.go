package domain

import "testing"

func TestNewStudentRequiresName(t *testing.T) {
	for _, name := range []string{"", " \t\n"} {
		if _, err := NewStudent(name); err == nil {
			t.Errorf("NewStudent(%q) accepted an empty name", name)
		}
	}
	if got, err := NewStudent(" Ada "); err != nil || got.Name() != " Ada " {
		t.Fatalf("NewStudent returned %#v, %v", got, err)
	}
}

func TestNewAssignmentRequiresTitle(t *testing.T) {
	if _, err := NewAssignment("  ", "description"); err == nil {
		t.Fatal("empty title was accepted")
	}
	if _, err := NewAssignment("Task", "description"); err != nil {
		t.Fatalf("valid assignment rejected: %v", err)
	}
}

func TestSubmissionRequiresReferencesAndValidArtifact(t *testing.T) {
	artifact, err := NewArtifact("main.go", 12)
	if err != nil {
		t.Fatalf("valid artifact rejected: %v", err)
	}
	if _, err := NewSubmission(1, 2, artifact); err != nil {
		t.Fatalf("valid submission rejected: %v", err)
	}
	if _, err := NewSubmission(0, 2, artifact); err == nil {
		t.Fatal("invalid student reference was accepted")
	}
	if _, err := NewSubmission(1, 0, artifact); err == nil {
		t.Fatal("invalid assignment reference was accepted")
	}
	if _, err := NewArtifact(" ", 1); err == nil {
		t.Fatal("empty filename was accepted")
	}
	if _, err := NewArtifact("main.go", -1); err == nil {
		t.Fatal("negative artifact size was accepted")
	}
	if _, err := artifact.WithStorageKey("../outside"); err == nil {
		t.Fatal("unsafe storage key was accepted")
	}
}
