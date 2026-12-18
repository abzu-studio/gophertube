package cli

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"time"
)

var errIndex = errors.New("unsupported MP4 segment index")

// Convert the flat ISO BMFF sidx box to byte ranges. Media stays on the CDN.
func mediaPlaylist(data []byte, source string) (string, error) {
	be := binary.BigEndian
	for pos := 0; len(data)-pos >= 8; {
		size := int(be.Uint32(data[pos:]))
		if size < 8 || size > len(data)-pos {
			return "", errIndex
		}
		end := pos + size
		if string(data[pos+4:pos+8]) != "sidx" {
			pos = end
			continue
		}
		box := data[pos:end]
		if pos == 0 || len(box) < 32 || box[8] != 0 {
			return "", errIndex
		}
		scale := be.Uint32(box[16:])
		count := int(be.Uint16(box[30:]))
		// Bound manifest memory even for pathological indexes or very long URLs.
		if scale == 0 || count == 0 || len(box) != 32+count*12 || count*(len(source)+96) > 8<<20 {
			return "", errIndex
		}
		offset := int64(end) + int64(be.Uint32(box[24:]))
		var body strings.Builder
		longest := 0.0
		for i := 32; i < len(box); i += 12 {
			size, duration := be.Uint32(box[i:]), be.Uint32(box[i+4:])
			if size == 0 || size>>31 != 0 || duration == 0 {
				return "", errIndex
			}
			seconds := float64(duration) / float64(scale)
			longest = max(longest, seconds)
			fmt.Fprintf(&body, "#EXTINF:%.6f,\n#EXT-X-BYTERANGE:%d@%d\n%s\n", seconds, size, offset, source)
			offset += int64(size)
		}
		return fmt.Sprintf(`#EXTM3U
#EXT-X-VERSION:7
#EXT-X-TARGETDURATION:%.0f
#EXT-X-PLAYLIST-TYPE:VOD
#EXT-X-MAP:URI="%s",BYTERANGE="%d@0"
%s#EXT-X-ENDLIST
`, math.Ceil(longest), source, pos, body.String()), nil
	}
	return "", errIndex
}

func fetchIndex(ctx context.Context, source string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", source, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Range", "bytes=0-65535")
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 {
		return "", errIndex
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return "", err
	}
	return mediaPlaylist(b, source)
}

const master = `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Stereo",DEFAULT=YES,AUTOSELECT=YES,URI="audio.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=24000000,AUDIO="a"
video.m3u8
`

// Only the three in-memory manifests are served, never files or arbitrary URLs.
func serveStreams(video, audio string) (string, func(), error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		name, text string
		err        error
	}
	results := make(chan result, 2)
	for name, source := range map[string]string{"video.m3u8": video, "audio.m3u8": audio} {
		go func() {
			text, err := fetchIndex(ctx, source)
			results <- result{name, text, err}
		}()
	}
	pages := map[string]string{"master.m3u8": master}
	for range 2 {
		r := <-results
		if r.err != nil {
			return "", nil, r.err
		}
		pages[r.name] = r.text
	}
	return serveManifests(pages)
}

func serveManifests(pages map[string]string) (string, func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	prefix := "/" + rand.Text() + "/"
	addr := ln.Addr().String()
	srv := &http.Server{ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := strings.CutPrefix(r.URL.Path, prefix)
		text, exists := pages[name]
		if r.Host != addr || !ok || !exists || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, text)
	})}
	go srv.Serve(ln)
	return "http://" + addr + prefix + "master.m3u8", func() { srv.Close() }, nil
}
