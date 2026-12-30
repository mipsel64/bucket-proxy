package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vietanhduong/bucket-proxy/pkg/bucket/types"
)

// fakeBucket maps object names to contents and follows the gcs client: an empty path is an error,
// and a path that is only a prefix of an object name is a directory that cannot be downloaded.
type fakeBucket map[string]string

func (b fakeBucket) ObjectMetadata(_ context.Context, path string) (*types.ObjectMetadata, error) {
	if path == "" {
		return nil, types.ErrEmptyPath
	}
	if _, ok := b[path]; ok {
		return &types.ObjectMetadata{Name: path}, nil
	}
	for name := range b {
		if strings.HasPrefix(name, path) {
			return &types.ObjectMetadata{Name: path, IsDirectory: true}, nil
		}
	}
	return nil, nil
}

func (b fakeBucket) Download(_ context.Context, path string, _ types.DownloadOptions) (*types.DownloadResponse, error) {
	content, ok := b[path]
	if !ok {
		return nil, errors.New("object doesn't exist")
	}
	return &types.DownloadResponse{Reader: strings.NewReader(content)}, nil
}

func TestProxy(t *testing.T) {
	plain := fakeBucket{"icons/logo.svg": "logo"}
	site := fakeBucket{"index.html": "home", "icons/logo.svg": "logo"}

	tests := []struct {
		name     string
		bucket   fakeBucket
		webMode  bool
		path     string
		wantCode int
		wantBody string
	}{
		{"object is served", plain, false, "/icons/logo.svg", http.StatusOK, "logo"},
		{"missing object is not found", plain, false, "/nope", http.StatusNotFound, "not found\n"},
		{"root is not found", plain, false, "/", http.StatusNotFound, "not found\n"},
		{"directory is not found", plain, false, "/icons/", http.StatusNotFound, "not found\n"},
		{"web mode root serves the index page", site, true, "/", http.StatusOK, "home"},
		{"web mode directory is not found", site, true, "/icons", http.StatusNotFound, "not found\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, handler := New(tt.bucket, WithWebMode(tt.webMode)).HttpHandler()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			body, err := io.ReadAll(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.wantCode || string(body) != tt.wantBody {
				t.Fatalf("GET %s = %d %q, want %d %q", tt.path, rec.Code, body, tt.wantCode, tt.wantBody)
			}
		})
	}
}
