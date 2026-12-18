package services

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestThumbnailPool(t *testing.T) {
	t.Setenv("GOPHERTUBE_PREVIEW_CACHE", t.TempDir())
	var connections, requests atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/missing" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("\xff\xd8\xff"))
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			connections.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()
	for i := range 2 {
		if cacheThumbnailOptimized(fmt.Sprintf("%s/%d", srv.URL, i)) == "" {
			t.Fatal("not cached")
		}
	}
	cacheThumbnailOptimized(srv.URL + "/missing")
	if requests.Load() != 3 || connections.Load() != 1 {
		t.Fatalf("requests=%d connections=%d", requests.Load(), connections.Load())
	}
}
func TestThumbnailFallback(t *testing.T) {
	t.Setenv("GOPHERTUBE_PREVIEW_CACHE", t.TempDir())
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/mqdefault.jpg" || r.URL.RawQuery != "key=default" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("\xff\xd8\xff"))
	}))
	defer srv.Close()
	if tryFallbackThumbnails(srv.URL+"/hqdefault.jpg?key=default") == "" || requests.Load() != 1 {
		t.Fatalf("bad fallback: %d requests", requests.Load())
	}
}
