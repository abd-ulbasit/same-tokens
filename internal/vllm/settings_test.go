package vllm

import (
	"context"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func settings(log string) (record.Server, bool, error) {
	return Client{}.Settings(context.Background(), strings.NewReader(log))
}

var want = record.Server{Build: "vLLM v0.36.0", Info: "dtype=torch.float32 max_seq_len=256 seed=0 " +
	"enable_prefix_caching=False speculative_config=None max_num_batched_tokens=2048 async_scheduling=False"}

func TestSettings(t *testing.T) {
	got, complete, err := settings(readFile(t, "server.log"))
	if err != nil || !complete || got != want {
		t.Errorf("%+v, %v, %v; want %+v", got, complete, err, want)
	}
}

// Until the line that ends the start is there, more may be coming.
func TestSettingsOfAServerThatIsStillStarting(t *testing.T) {
	full := readFile(t, "server.log")
	at := strings.Index(full, started)
	for name, log := range map[string]string{
		"nothing":                     "",
		"up to that line":             full[:at],
		"that line without its end":   full[:at+len(started)],
		"that line, quoted by others": strings.Replace(full, started, "x: "+started, 1),
	} {
		if got, complete, err := settings(log); complete || err != nil {
			t.Errorf("%s: %+v, %v, %v", name, got, complete, err)
		}
	}
}

// Handmade: no server started this way leaves a word out. A server that is ready
// has written all it will, so a word that is not there is left out of what the
// log says, for the judge to see. Nothing is waited for.
func TestHandmadeSettingsOfAStartedServerThatLacksAWord(t *testing.T) {
	full := readFile(t, "server.log")
	for _, c := range []struct{ word, rest, lacks string }{
		{"dtype=torch.float32, ", "", "dtype="},
		{"max_seq_len=256, ", "", "max_seq_len="},
		{"seed=0, ", "", "seed="},
		{"enable_prefix_caching=False, enable_chunked", "enable_chunked", "enable_prefix_caching="},
		{"speculative_config=None, ", "", "speculative_config="},
		{"'max_num_batched_tokens': 2048, ", "", "max_num_batched_tokens="},
		{", 'async_scheduling': False", "", "async_scheduling="},
	} {
		log := strings.Replace(full, c.word, c.rest, 1)
		got, complete, err := settings(log)
		if log == full || err != nil || !complete || strings.Contains(got.Info, c.lacks) || got.Build != want.Build ||
			len(strings.Fields(got.Info)) != len(strings.Fields(want.Info))-1 {
			t.Errorf("without %s: %+v, %v, %v", c.lacks, got, complete, err)
		}
	}
	// Without the line of the config there is no build either.
	at := strings.Index(full, "(EngineCore")
	log := full[:at] + full[at+strings.Index(full[at:], "\n")+1:]
	got, complete, err := settings(log)
	if err != nil || !complete || got.Build != "" || got.Info != "max_num_batched_tokens=2048 async_scheduling=False" {
		t.Errorf("without the config: %+v, %v, %v", got, complete, err)
	}
}

// A value is taken up to the comma that ends it, not to one inside it.
func TestHandmadeSettingsWithALongValue(t *testing.T) {
	long := "speculative_config=SpeculativeConfig(method='a,b)', quote='it\\'s, so', sizes=[1, 2], other={'x': 1, 'y': 2})"
	got, complete, err := settings(strings.Replace(readFile(t, "server.log"), "speculative_config=None", long, 1))
	if err != nil || !complete || !strings.Contains(got.Info, long+" max_num_batched_tokens=2048") {
		t.Errorf("%q, %v, %v", got.Info, complete, err)
	}
}

// A folder in a value does not get into the file.
func TestHandmadeSettingsWithAFolder(t *testing.T) {
	// Built from two parts so that this file holds no home path itself.
	long := "speculative_config=SpeculativeConfig(model='/" + "home/someone/m')"
	got, complete, err := settings(strings.Replace(readFile(t, "server.log"), "speculative_config=None", long, 1))
	if err != nil || !complete || strings.Contains(got.Info, "someone") ||
		!strings.Contains(got.Info, "(path)") || !strings.Contains(got.Info, " async_scheduling=False") {
		t.Errorf("%q, %v, %v", got.Info, complete, err)
	}
}

func TestHandmadeSettingsThatCannotBeRight(t *testing.T) {
	full := readFile(t, "server.log")
	config := full[strings.Index(full, "(EngineCore"):]
	config = config[:strings.Index(config, "\n")+1]
	for name, c := range map[string]struct{ log, says string }{
		"two other configs": {full + strings.Replace(config, "seed=0", "seed=1", 1), "line 24: seed is there twice"},
		"a word twice":      {strings.Replace(full, "seed=0, ", "seed=0, seed=1, ", 1), "line 2: seed is there twice"},
		"a bracket open":    {strings.Replace(full, "seed=0, ", "seed=(0, ", 1), "line 2: a bracket or a quote"},
		"a quote open":      {strings.Replace(full, "'host': 'HOST'", "'host': 'HOST", 1), "line 1: a bracket or a quote"},
		"closed too often":  {strings.Replace(full, "seed=0, ", "seed=0), ", 1), "line 2: a bracket or a quote"},
		"two versions":      {full + strings.Replace(config, "(v0.36.0)", "(v0.37.0)", 1), "line 24: build is there twice"},
	} {
		got, complete, err := settings(c.log)
		if err == nil || complete || got != (record.Server{}) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %+v, %v, %v; want %q", name, got, complete, err, c.says)
		}
	}
	// The same lines a second time say nothing new.
	if got, complete, err := settings(full + config); err != nil || !complete || got != want {
		t.Errorf("a line twice: %+v, %v, %v", got, complete, err)
	}
}

// started is the line of the real log that ends the start.
const started = "INFO:     Application startup complete."

// Whatever the log holds: an error says nothing else, what is read can go into a
// file, and a line without its end changes nothing.
func FuzzSettings(f *testing.F) {
	log := readFile(f, "server.log")
	f.Add(log[:strings.Index(log, "Iteration(")], "tail")
	f.Add(started+"\n", "(EngineCore")
	f.Fuzz(func(t *testing.T, log, tail string) {
		got, complete, err := settings(log)
		if err != nil {
			if complete || got != (record.Server{}) {
				t.Errorf("%q: %+v, %v beside %v", log, got, complete, err)
			}
			return
		}
		if record.Clean(got.Info) != got.Info {
			t.Errorf("%q: Info holds what a file may not: %q", log, got.Info)
		}
		if strings.HasSuffix(log, "\n") && !strings.Contains(tail, "\n") {
			if again, _, _ := settings(log + tail); again != got {
				t.Errorf("%q: a line without its end changed the settings", tail)
			}
		}
	})
}
