package services

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSearchDefersPreviews(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	t.Setenv("GOPHERTUBE_PREVIEW_CACHE", t.TempDir())
	var calls atomic.Int32
	httpClient = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		body := `var ytInitialData = {"contents":[{"videoRenderer":{"title":{"runs":[{"text":"one"}]},"videoId":"abc","thumbnail":{"thumbnails":[{"url":"https://i.ytimg.com/vi/abc/hqdefault.jpg"}]}}}]};`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	complete := false
	vs, err := SearchYouTube("sample", 1, func(i, n int) { complete = i == n })
	if err != nil || len(vs) != 1 || vs[0].Thumbnail == "" || calls.Load() != 1 || !complete {
		t.Fatalf("search %v requests %d complete %t", err, calls.Load(), complete)
	}
}
func TestPreviewCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPHERTUBE_PREVIEW_CACHE", dir)
	old := httpClient
	defer func() { httpClient = old }()
	calls := 0
	httpClient = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("\xff\xd8\xff"))}, nil
	})}
	for _, bad := range []string{"file:///etc/passwd", "https://i.ytimg.com.example.org/a", "http://i.ytimg.com/a", "https://i.ytimg.com@localhost/a"} {
		if PreviewThumbnail(bad) != "" {
			t.Fatal(bad)
		}
	}
	const good = "https://i.ytimg.com/vi/test/hqdefault.jpg"
	path := PreviewThumbnail(good)
	if !strings.HasPrefix(path, dir+"/") || PreviewThumbnail(good) != path || calls != 1 {
		t.Fatalf("path %q calls %d", path, calls)
	}
}
