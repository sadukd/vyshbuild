package analyzer

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"vyshbuild/build/internal/domain"
)

const (
	maxEntries            = 1000
	maxEntryBytes   int64 = 10 << 20
	maxArchiveBytes int64 = 50 << 20
)

var sourceExtensions = map[string]bool{
	".go": true, ".c": true, ".cpp": true, ".h": true, ".hpp": true,
	".py": true, ".rs": true, ".java": true, ".js": true, ".ts": true,
}

// Analyze applies the assignment's lightweight checks without compiling or
// executing submitted code.
func Analyze(name string, data []byte) []domain.Rule {
	rules := []domain.Rule{domain.NewRule("NON_EMPTY", len(data) > 0)}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".zip" {
		source, readable := inspectZIP(data)
		return append(rules,
			domain.NewRule("READABLE_ZIP", readable),
			domain.NewRule("SOURCE_FILE_PRESENT", source),
		)
	}
	return append(rules, domain.NewRule("SUPPORTED_EXTENSION", sourceExtensions[ext]))
}

func inspectZIP(data []byte) (bool, bool) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > maxEntries {
		return false, false
	}
	var expanded int64
	hasSource := false
	for _, file := range archive.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		if unsafeArchivePath(name) || file.Mode()&os.ModeSymlink != 0 || file.UncompressedSize64 > uint64(maxEntryBytes) {
			return false, false
		}
		expanded += int64(file.UncompressedSize64)
		if expanded > maxArchiveBytes {
			return false, false
		}
		if file.FileInfo().IsDir() {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return false, false
		}
		read, readErr := io.Copy(io.Discard, io.LimitReader(reader, maxEntryBytes+1))
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || read > maxEntryBytes {
			return false, false
		}
		if read > 0 && sourceExtensions[strings.ToLower(filepath.Ext(name))] {
			hasSource = true
		}
	}
	return true, hasSource
}

func unsafeArchivePath(name string) bool {
	if name == "" || filepath.IsAbs(name) || strings.HasPrefix(name, "/") {
		return true
	}
	if len(name) >= 2 && ((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z')) && name[1] == ':' {
		return true
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}
