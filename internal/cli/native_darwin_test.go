package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/krishnassh/gophertube/internal/types"
)

func TestNativeSplit(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d+":/usr/bin:/bin")
	t.Setenv("GOPHERTUBE_PLAYER", "")
	t.Setenv("OUT", d+"/out")
	for name, script := range map[string]string{"yt-dlp": `echo "$@" > "$OUT.args"; printf '%s\n' https://cdn.googlevideo.com/v https://cdn.googlevideo.com/a`, "gophertube-player": `test "$#" = 0 || exit 1; cat > "$OUT"`} {
		if err := os.WriteFile(d+"/"+name, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	v := types.Video{Title: "A & B", URL: "https://www.youtube.com/watch?v=abc"}
	resolved, ok := resolveNative(v, "2160p", true)
	if !ok || !launchNative(d+"/gophertube-player", resolved) {
		t.Fatal("native launch failed")
	}
	b, err := os.ReadFile(d + "/out")
	var req nativeRequest
	if err != nil || json.Unmarshal(b, &req) != nil || req.Video != "https://cdn.googlevideo.com/v" || req.Audio != "https://cdn.googlevideo.com/a" || !req.Fullscreen || req.Title != v.Title {
		t.Fatal(string(b))
	}
	args, _ := os.ReadFile(d + "/out.args")
	if !strings.Contains(string(args), "height<=2160") || !strings.Contains(string(args), "av01") {
		t.Fatal(string(args))
	}
	for _, bad := range []string{"file:///tmp/v", "https://localhost/v", "https://cdn.googlevideo.com.evil.invalid/v", "https://cdn.googlevideo.com:88/v", "https://test/v\nhttp://test/a", "https://test/v\nhttps://test/a\nhttps://test/b"} {
		if _, ok := nativeStreams(bad); ok {
			t.Fatal(bad)
		}
	}
	for _, override := range []string{"mpv", "quicktime"} {
		t.Setenv("GOPHERTUBE_PLAYER", override)
		if nativePlayer() != "" {
			t.Fatal(override)
		}
	}
}

// Run with the compiled helper and an explicitly selected public video.
func TestLiveNative(t *testing.T) {
	helper := os.Getenv("GOPHERTUBE_TEST_HELPER")
	page := os.Getenv("GOPHERTUBE_TEST_VIDEO")
	if helper == "" || page == "" {
		t.Skip("set integration test inputs")
	}
	quality := os.Getenv("GOPHERTUBE_TEST_QUALITY")
	if quality == "" {
		quality = "1080p"
	}
	t.Setenv("GOPHERTUBE_SMOKE", strings.TrimSuffix(quality, "p"))
	if !playNative(helper, types.Video{Title: "Playback check", URL: page}, quality, false) {
		t.Fatal("native playback check failed")
	}
}
