package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"vyshbuild/store/internal/application"
)

type Local struct{ root string }

func NewLocal(root string) (*Local, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("artifact directory is empty")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, fmt.Errorf("create artifact directory: %w", err)
	}
	return &Local{root: root}, nil
}

func (s *Local) Save(ctx context.Context, source io.Reader, limit int64) (string, int64, error) {
	file, err := os.CreateTemp(s.root, "artifact-")
	if err != nil {
		return "", 0, fmt.Errorf("create artifact file: %w", err)
	}
	key := filepath.Base(file.Name())
	size, copyErr := io.Copy(file, io.LimitReader(contextReader{ctx: ctx, source: source}, limit+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || size > limit {
		removeErr := os.Remove(file.Name())
		if size > limit {
			if removeErr != nil {
				return "", size, errors.Join(application.ErrCompensation, application.ErrTooLarge, copyErr, closeErr, removeErr)
			}
			return "", size, errors.Join(application.ErrTooLarge, copyErr, closeErr)
		}
		primary := copyErr
		if primary == nil {
			primary = closeErr
		}
		writeErr := fmt.Errorf("write artifact: %w", primary)
		if removeErr != nil {
			return "", size, errors.Join(application.ErrCompensation, writeErr, removeErr)
		}
		return "", size, writeErr
	}
	return key, size, nil
}

func (s *Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if !safeKey(key) {
		return nil, fmt.Errorf("invalid artifact storage key")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(s.root, key))
	if err != nil {
		return nil, fmt.Errorf("open artifact: %w", err)
	}
	return file, nil
}

func (s *Local) Delete(ctx context.Context, key string) error {
	if !safeKey(key) {
		return fmt.Errorf("invalid artifact storage key")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.root, key)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove artifact: %w", err)
	}
	return nil
}

func safeKey(key string) bool {
	return len(key) > len("artifact-") && filepath.Base(key) == key && !strings.ContainsAny(key, `/\\`) && strings.HasPrefix(key, "artifact-")
}

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.source.Read(p)
}
