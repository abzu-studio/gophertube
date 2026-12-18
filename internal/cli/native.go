package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/krishnassh/gophertube/internal/types"
)

type nativeRequest struct {
	Video, Audio, Title string
	Fullscreen          bool
}

func nativePlayer() string {
	if runtime.GOOS != "darwin" || !preferQuickTime() || strings.EqualFold(os.Getenv("GOPHERTUBE_PLAYER"), "quicktime") {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	helper := filepath.Join(filepath.Dir(exe), "gophertube-player")
	if info, err := os.Stat(helper); err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return ""
	}
	return helper
}

func nativeStreams(raw string) (nativeRequest, bool) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) > 2 {
		return nativeRequest{}, false
	}
	for _, line := range lines {
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Host, ".googlevideo.com") || u.User != nil || strings.ContainsAny(line, "\"\r\t ") || len(line) > 8192 {
			return nativeRequest{}, false
		}
	}
	req := nativeRequest{Video: lines[0]}
	if len(lines) == 2 {
		req.Audio = lines[1]
	}
	return req, true
}

func resolveNative(v types.Video, quality string, fullscreen bool) (nativeRequest, bool) {
	height, err := strconv.Atoi(strings.TrimSuffix(quality, "p"))
	if err != nil || height <= 0 {
		return nativeRequest{}, false
	}
	format := fmt.Sprintf(`bestvideo[ext=mp4][protocol=https][vcodec~="^(av01|avc1)"][height<=%[1]d]+bestaudio[ext=m4a][protocol=https][audio_channels<=2][acodec^=mp4a]/best[ext=mp4][protocol=https][vcodec^=avc1][acodec^=mp4a][height=%[1]d]`, height)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "--no-playlist", "-g", "-f", format, "--", v.URL).Output()
	if err != nil {
		return nativeRequest{}, false
	}
	req, ok := nativeStreams(string(out))
	req.Title = v.Title
	req.Fullscreen = fullscreen
	return req, ok
}

func launchNative(helper string, req nativeRequest) bool {
	data, err := json.Marshal(req)
	if err != nil {
		return false
	}
	cmd := exec.Command(helper)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	return cmd.Run() == nil
}

func playNative(helper string, v types.Video, quality string, fullscreen bool) bool {
	req, ok := resolveNative(v, quality, fullscreen)
	if !ok {
		fmt.Fprintln(os.Stderr, "No compatible native stream resolved.")
		return false
	}
	if req.Audio != "" {
		playlist, closeStream, err := serveStreams(req.Video, req.Audio)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Could not prepare audio/video playlists.")
			return false
		}
		defer closeStream()
		req.Video = playlist
		req.Audio = ""
	}
	return launchNative(helper, req)
}
