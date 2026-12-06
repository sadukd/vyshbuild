package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"vyshbuild/build/internal/application"
)

const maxArtifactBytes = 10 << 20

type StoreClient struct {
	baseURL string
	client  *http.Client
}

func NewStoreClient(baseURL string) *StoreClient {
	return &StoreClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *StoreClient) FetchArtifact(ctx context.Context, id int64) (string, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/artifacts/%d", c.baseURL, id), nil)
	if err != nil {
		return "", nil, fmt.Errorf("create Store artifact request: %w", application.ErrStoreUnavailable)
	}
	response, err := c.client.Do(request)
	if err != nil {
		var networkErr net.Error
		if errors.As(err, &networkErr) && networkErr.Timeout() {
			return "", nil, fmt.Errorf("request Store artifact timed out: %w", application.ErrStoreTimeout)
		}
		return "", nil, fmt.Errorf("request Store artifact: %w", application.ErrStoreUnavailable)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("Store artifact endpoint returned HTTP %d: %w", response.StatusCode, application.ErrArtifactUnavailable)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxArtifactBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("read Store artifact response: %w", application.ErrArtifactUnavailable)
	}
	if len(content) > maxArtifactBytes {
		return "", nil, application.ErrArtifactTooLarge
	}
	filename := "artifact"
	if _, params, parseErr := mime.ParseMediaType(response.Header.Get("Content-Disposition")); parseErr == nil && params["filename"] != "" {
		filename = params["filename"]
	}
	return filename, content, nil
}
