package llama

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestReadLogReadsTheSavedLogs(t *testing.T) {
	for name, want := range map[string]struct {
		step    int
		shared  bool
		streams int
		// The two shorter saved logs were cut before the line "model loaded".
		complete bool
	}{
		"server-ub1.log":   {1, true, 1, true},
		"server-ub512.log": {512, true, 1, false},
		"server-sep.log":   {1, false, 8, false}, // without -kvu
	} {
		got, complete, err := ReadLog(strings.NewReader(saved(t, name)))
		if err != nil || got.LargestStep != want.step || got.SharedMemory != want.shared || got.Streams != want.streams {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, want)
		}
		if complete != want.complete {
			t.Errorf("%s: complete is %v", name, complete)
		}
		if !strings.HasPrefix(got.Build, "build 13647 (00756dea4) with ") ||
			!strings.HasPrefix(got.Info, "system_info: n_threads = 2 ") || got.Backend != "" {
			t.Errorf("%s: build %q, info %q, backend %q", name, got.Build, got.Info, got.Backend)
		}
		if got.Start != "" || got.Memory != 0 || got.Limit != 0 {
			t.Errorf("%s: filled what the log does not know: %+v", name, got)
		}
	}
}

// The Mac build does not print this line. It is from the log of the b13647
// build for Linux on arm64.
const backend = "0.00.019.400 I load_backend: loaded CPU backend from /opt/llama-b13647/libggml-cpu-armv8.2_2.so\n"

func TestReadLogBackend(t *testing.T) {
	// The second is the same file as Windows would write it, made up.
	windows := `load_backend: loaded CPU backend from C:\x y\libggml-cpu-armv8.2_2.so` + "\r\n"
	for _, line := range []string{backend, windows} {
		got, _, err := ReadLog(strings.NewReader(line))
		if err != nil || got != (record.Server{Backend: "libggml-cpu-armv8.2_2.so"}) {
			t.Errorf("got %+v, %v", got, err)
		}
	}
}

func TestReadLogSaysWhetherTheSettingsAreComplete(t *testing.T) {
	for log, want := range map[string]bool{
		"0.00.426.338 I srv  server_run_i: model loaded\n":  true,
		"srv  server_run_i: model loaded\r\n":               true,
		"srv  server_run_i: model loaded":                   false, // not finished
		"srv  server_run_i: model loaded twice\n":           false,
		"I llama_model_loader: - kv 1: x = model loaded\n":  false,
		"srv  load_model: initializing, the model loaded\n": false,
	} {
		if _, complete, err := ReadLog(strings.NewReader(log)); err != nil || complete != want {
			t.Errorf("%q: complete is %v, %v", log, complete, err)
		}
	}
}

func TestReadLogDoesNotGuess(t *testing.T) {
	for _, log := range []string{
		"",
		"I srv    load_model: initializing, n_slots = 8, kv_unified = 'true'\n",
		"I llama_model_loader: - kv  1: general.name str = llama_context: n_ubatch = 7\n",
		"llama_context: n_ubatch = 5", // half written: there is no end of line
	} {
		if got, _, err := ReadLog(strings.NewReader(log)); err != nil || got != (record.Server{}) {
			t.Errorf("%q: got %+v, %v", log, got, err)
		}
	}
}

func TestReadLogRefuses(t *testing.T) {
	for _, c := range []struct{ log, want string }{
		{"llama_context: n_ubatch = 1\nllama_context: n_ubatch = 512\n", `n_ubatch is there twice, as "1" and as "512"`},
		{"llama_context: kv_unified = false\nllama_context: kv_unified = true\n", "kv_unified is there twice"},
		{"llama_kv_cache: size = 9 MiB ( 8/1 seqs), K\nllama_kv_cache: size = 9 MiB ( 8/8 seqs), K\n", "streams is there twice"},
		{"build 1 (a)\nbuild 2 (b)\n", "build is there twice"},
		{"system_info: a\nsystem_info: b\n", "system_info is there twice"},
		{backend + strings.Replace(backend, "armv8.2_2", "armv8.0_1", 1), "CPU backend is there twice"},
		{"llama_context: n_ubatch = many\n", `n_ubatch is "many"`},
		{"llama_context: n_ubatch = 0\n", "want 1 or more"},
		{"llama_context: kv_unified = 1\n", "want true or false"},
	} {
		got, _, err := ReadLog(strings.NewReader(c.log))
		if err == nil || got != (record.Server{}) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %+v and %v, want %q", c.log, got, err, c.want)
		}
	}
	// The same value twice says the same thing.
	if got, _, err := ReadLog(strings.NewReader(backend + backend)); err != nil || got.Backend == "" {
		t.Errorf("the same line twice: %+v, %v", got, err)
	}
	if _, _, err := ReadLog(iotest.ErrReader(io.ErrClosedPipe)); err == nil {
		t.Error("a failing reader gave no error")
	}
}
