package filesystem

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"vyshbuild/store/internal/application"
)

func TestSaveAndOpenArtifact(t *testing.T) {
	storage, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, size, err := storage.Save(context.Background(), strings.NewReader("source"), 100)
	if err != nil || size != 6 || !safeKey(key) {
		t.Fatalf("Save = %q, %d, %v", key, size, err)
	}
	file, err := storage.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || string(contents) != "source" {
		t.Fatalf("artifact contents = %q, %v", contents, err)
	}
}

func TestSaveRemovesOversizedPartialFile(t *testing.T) {
	directory := t.TempDir()
	storage, err := NewLocal(directory)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = storage.Save(context.Background(), strings.NewReader("too large"), 3)
	if !errors.Is(err, application.ErrTooLarge) {
		t.Fatalf("Save error = %v, want ErrTooLarge", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("partial artifact files remain: %v", entries)
	}
}

func TestOpenRejectsUnsafeStorageKey(t *testing.T) {
	storage, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../artifact-x", `artifact-..\x`, "other-x", "artifact-"} {
		if _, err := storage.Open(context.Background(), key); err == nil {
			t.Errorf("Open accepted unsafe key %q", key)
		}
	}
}
