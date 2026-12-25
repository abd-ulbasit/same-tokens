package fake

// The fake speaks three ways. Adding the third may not change a byte of what the
// first two say: their replies to a fixed list of requests are held by digest,
// taken before the third way was written.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

// said is everything a server replies, in one text.
func said(t *testing.T, handler http.Handler, requests [][3]string) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	var all strings.Builder
	for _, q := range requests {
		r, err := http.NewRequest(q[0], server.URL+q[1], strings.NewReader(q[2]))
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		header := response.Header
		header.Del("Date")
		fmt.Fprintf(&all, "%s %s %d\n", q[0], q[1], response.StatusCode)
		header.Write(&all)
		all.Write(body)
		all.WriteString("\n")
	}
	system := fmt.Sprintf("system=%s/%s", runtime.GOOS, runtime.GOARCH)
	return strings.ReplaceAll(all.String(), system, "system=OS/ARCH")
}

func sameBytes(t *testing.T, got, want string) {
	t.Helper()
	// The length of /state depends on the name of the system.
	text := []byte(got)
	if i := bytes.Index(text, []byte("Content-Length")); i >= 0 {
		lines := strings.Split(got, "\n")
		for n, line := range lines {
			if strings.HasPrefix(line, "Content-Length") && n > 0 && strings.HasPrefix(lines[n-1], "GET /state") {
				lines[n] = "Content-Length: N"
			}
		}
		text = []byte(strings.Join(lines, "\n"))
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(text)); sum != want {
		t.Errorf("the replies have the digest %s, want %s:\n%s", sum, want, text)
	}
}

func TestLlamaAnswersTheSameBytes(t *testing.T) {
	t.Parallel()
	handler, err := New(Options{Slots: 8, Memory: 4096, Limit: 512, State: t.TempDir(), Log: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	ask := `{"prompt":[5,6,7],"n_predict":6,"temperature":0,"ignore_eos":true,"return_tokens":true,` +
		`"cache_prompt":false,"timings_per_token":true`
	sameBytes(t, said(t, handler, [][3]string{
		{"GET", "/health", ""}, {"POST", "/completion", ask + "}"}, {"POST", "/completion", ask + `,"stream":true}`},
		{"POST", "/completion", `{"prompt":[]}`}, {"GET", "/metrics", ""},
	}), "24171027641869768b3695f52b5ade00fd73248ffa47ae9b3c7ce3aa7d9b8870")
}

func TestEngineAnswersTheSameBytes(t *testing.T) {
	t.Parallel()
	handler, err := NewEngine(EngineOptions{Together: 8, Blocks: 64, State: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ask := `{"tokens":[5,6,7],"length":6,"temperature":0,"seed":0}`
	sameBytes(t, said(t, handler, [][3]string{
		{"POST", "/answer", ask}, {"POST", "/answer", ask}, {"POST", "/answer", `{"tokens":[]}`}, {"GET", "/state", ""},
	}), "c7486f7b905bec4fdaffab5d39410bae562f8a86373166b88a2d54754c2895b6")
}
