package cli

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func preferQuickTime() bool {
	return runtime.GOOS == "darwin" && !strings.EqualFold(os.Getenv("GOPHERTUBE_PLAYER"), "mpv")
}

func quickTimeFile(path string) bool {
	if !preferQuickTime() {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mov", ".mp4", ".m4v", ".m4a", ".mp3", ".wav", ".aif", ".aiff":
		abs, err := filepath.Abs(path)
		return err == nil && exec.Command("open", "-a", "QuickTime Player", abs).Run() == nil
	}
	return false
}

func quickTimeFormat(quality string) string {
	format := "best[ext=mp4][vcodec^=avc1][acodec^=mp4a]"
	if quality == "Audio" {
		format = "bestaudio[ext=m4a][acodec^=mp4a]"
	} else if h, err := strconv.Atoi(strings.TrimSuffix(quality, "p")); err == nil && h > 0 {
		op := "="
		if strings.EqualFold(os.Getenv("GOPHERTUBE_PLAYER"), "quicktime") {
			op = "<="
		}
		format += "[height" + op + strconv.Itoa(h) + "]"
	}
	return format
}

// QuickTime needs one playable URL, not separate DASH video and audio tracks.
func quickTimeStream(page, quality string) bool {
	if !preferQuickTime() {
		return false
	}
	format := quickTimeFormat(quality)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "--no-playlist", "-g", "-f", format, "--", page).Output()
	if err != nil {
		return false
	}
	direct := strings.TrimSpace(string(out))
	u, err := url.Parse(direct)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return false
	}
	return exec.Command("open", "-a", "QuickTime Player", direct).Run() == nil
}
