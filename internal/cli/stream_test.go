package cli

import (
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPlaylistRanges(t *testing.T) {
	b := make([]byte, 60)
	binary.BigEndian.PutUint32(b, 16)
	copy(b[4:], "ftyp")
	binary.BigEndian.PutUint32(b[16:], 44)
	copy(b[20:], "sidx")
	binary.BigEndian.PutUint32(b[32:], 1000)
	b[47] = 1
	binary.BigEndian.PutUint32(b[48:], 100)
	binary.BigEndian.PutUint32(b[52:], 4150)
	text, err := mediaPlaylist(b, "https://example.org/movie")
	if err != nil || !strings.Contains(text, "#EXT-X-BYTERANGE:100@60") || !strings.Contains(text, "#EXTINF:4.150000") || !strings.Contains(text, "#EXT-X-TARGETDURATION:5") {
		t.Fatalf("%v %s", err, text)
	}
	for n := range len(b) {
		if _, err := mediaPlaylist(b[:n], "x"); err == nil {
			t.Fatal(n)
		}
	}
	b[48] = 128
	if _, err := mediaPlaylist(b, "x"); err == nil {
		t.Fatal("hierarchical index accepted")
	}
}
func TestPrivateManifests(t *testing.T) {
	entry, stop, err := serveManifests(map[string]string{"master.m3u8": master})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, tc := range []struct {
		path, host string
		status     int
	}{{entry, "", 200}, {entry, "invalid", 404}, {strings.Split(entry, "/")[0] + "//" + strings.Split(entry, "/")[2] + "/master.m3u8", "", 404}, {entry + ".bad", "", 404}} {
		req, err := http.NewRequest("GET", tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.host != "" {
			req.Host = tc.host
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != tc.status || (tc.status == 200 && string(b) != master) {
			t.Fatal(tc, res.StatusCode)
		}
	}
	stop()
	if resp, err := http.Get(entry); err == nil {
		resp.Body.Close()
		t.Fatal("listener survived shutdown")
	}
}
