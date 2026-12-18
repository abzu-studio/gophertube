package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/krishnassh/gophertube/internal/types"
	"github.com/urfave/cli/v3"
)

func TestQuickTime(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	t.Setenv("GOPHERTUBE_PLAYER", "")
	for name, script := range map[string]string{"open": `printf '%s\n' "$@" > "$OUT"`, "yt-dlp": `printf '%s\n' "$@" > "$OUT.args"; echo https://example.org/movie.mp4`} {
		if err := os.WriteFile(d+"/"+name, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OUT", d+"/out")
	a := app{cmd: &cli.Command{}}
	if err := a.watch(types.Video{URL: "https://www.youtube.com/watch?v=abc"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(d + "/out")
	if string(b) != "-a\nQuickTime Player\nhttps://example.org/movie.mp4\n" {
		t.Fatal(string(b))
	}
	if err := a.playFile(d + "/my movie.MP4"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(d + "/out")
	if !strings.Contains(string(b), d+"/my movie.MP4") {
		t.Fatal(string(b))
	}
}
func TestQuickTimeFormats(t *testing.T) {
	t.Setenv("GOPHERTUBE_PLAYER", "")
	if quickTimeFormat("720p") != "best[ext=mp4][vcodec^=avc1][acodec^=mp4a][height=720]" || quickTimeFormat("Audio") != "bestaudio[ext=m4a][acodec^=mp4a]" {
		t.Fatal("incompatible formats")
	}
	if quickTimeFile("test.webm") {
		t.Fatal("expected mpv for WebM")
	}
	t.Setenv("GOPHERTUBE_PLAYER", "mpv")
	if preferQuickTime() {
		t.Fatal("ignored override")
	}
}

func TestLiveQuickTime(t *testing.T) {
	page := os.Getenv("GOPHERTUBE_TEST_VIDEO")
	if page == "" {
		t.Skip("set GOPHERTUBE_TEST_VIDEO to open a real video")
	}
	if !quickTimeStream(page, "360p") {
		t.Fatal("QuickTime handoff failed")
	}
}
func TestMacPlayerPolicy(t *testing.T) {
	t.Setenv("GOPHERTUBE_PLAYER", "quicktime")
	if !strings.Contains(quickTimeFormat("720p"), "height<=720") {
		t.Error("explicit QuickTime should allow lower resolutions")
	}
	if !strings.Contains(strings.Join(mpvDefaults(), " "), "--hwdec=videotoolbox") {
		t.Error("expected hardware decode")
	}
	t.Setenv("GOPHERTUBE_PLAYER", "mpv")
	if strings.Contains(strings.Join(mpvDefaults(), " "), "hwdec") {
		t.Error("respect explicit mpv settings")
	}
}
