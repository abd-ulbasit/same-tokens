package table

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// toVLLM makes a made-up file of vLLM out of small: the same runs and kills,
// with a log that fits their counts and the settings that the judge asks for.
func toVLLM(r record.Record) record.Record {
	r.Speaks, r.Features = "vllm", "avx2"
	r.Unsaid = []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}
	r.Processor, r.Command = "a made-up processor", []string{"made-up-vllm", "--port", "{port}"}
	for i := range r.Servers {
		s := &r.Servers[i]
		s.Build, s.LargestStep, s.SharedMemory, s.Streams = "vLLM v0.0.0", 0, false, 0
		s.Info = "dtype=torch.float32 max_seq_len=256 seed=0 enable_prefix_caching=False " +
			"speculative_config=None max_num_batched_tokens=2048 async_scheduling=False"
	}
	for i := range r.Runs {
		run := &r.Runs[i]
		if run.Situation == record.Together {
			run.After.Calls = run.Before.Calls + 4
		}
		var pushed int64
		if run.Situation == record.LowMemory {
			run.After.Pushed, run.After.Lost, pushed = 1, 0, 1
		}
		logged(&run.Before, &run.After, int64(len(run.Answers))+pushed, 5*pushed)
	}
	for i := range r.Kills {
		k := &r.Kills[i]
		logged(&k.Before, &k.After, 1, 0)
		n := int64(len(k.Received))
		sent := int64(len(k.Rest.Sent) - k.Cut)
		k.First = &record.FirstHalf{After: record.Steps{Lines: n, Reads: 1, Context: sent, Next: n - 1}}
	}
	return r
}

// logged is the log of a server that did the work between the two readings;
// again are the context tokens that were calculated a second time.
func logged(before, after *record.Counters, reads, again int64) {
	before.Steps = &record.Steps{Lines: before.Calls}
	after.Steps = &record.Steps{Lines: after.Calls, Reads: reads, Context: after.Read - before.Read + again,
		Next: after.Written - before.Written - reads}
}

const threeLines = `Only tokens are compared: scores can differ where tokens do not.
"Sent together, calculated apart" is not here: with one token a step this server takes one request at a time.
How many tokens a push-out lost comes from this server's log alone: no counter checks that number.
`

func TestSavedVLLMTable(t *testing.T) {
	r := toVLLM(small(512))
	saved(t, "vllm", printed(t, r.Head, judge.Table(r), nil))
}

// The three lines stand under every table of vLLM, also one that is all
// refused, and under no other.
func TestThreeLinesUnderEveryTableOfVLLM(t *testing.T) {
	counts := toVLLM(small(512))
	refused := toVLLM(small(512))
	refused.Unsaid = nil
	for name, got := range map[string]string{
		"counts": printed(t, counts.Head, judge.Table(counts), nil), "all refused": printed(t, refused.Head, judge.Table(refused), nil),
		"no rows": printed(t, counts.Head, nil, nil),
	} {
		if !strings.HasSuffix(got, threeLines) || strings.Count(got, threeLines) != 1 {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	for name, h := range map[string]record.Head{"llama.cpp": head(512), "our engine": engineHead(),
		"another": {Speaks: "other"}} {
		got := printed(t, h, []judge.Row{{Name: record.Together}}, nil)
		for _, l := range strings.Split(strings.TrimSuffix(threeLines, "\n"), "\n") {
			if strings.Contains(got, l) {
				t.Errorf("%s holds %q", name, l)
			}
		}
	}
}

// The head of vLLM's table says what the settings in its log say, word for word.
func TestVLLMSettingsInTheHead(t *testing.T) {
	for want, infos := range map[string][]string{
		"Settings: dtype=torch.bfloat16 seed=0 (server's log)\n":       {"dtype=torch.bfloat16 seed=0", "dtype=torch.bfloat16 seed=0"},
		"Settings: not one value: a=1 | a=2 (server's log)\n":          {"a=1", "a=2"},
		"Settings: not one value: a=1 | not recorded (server's log)\n": {"a=1", ""},
		"Settings: not recorded (server's log)\n":                      nil,
	} {
		h := record.Head{Speaks: "vllm"}
		for _, info := range infos {
			h.Servers = append(h.Servers, record.Server{Info: info})
		}
		if got := printed(t, h, nil, nil); !strings.Contains(got, want) || strings.Contains(got, "Largest step") {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
}

// Under the killed rows of vLLM its own note stands, and llama.cpp's under none.
func TestTheKillNoteOfVLLM(t *testing.T) {
	rows := []judge.Row{{Name: record.Killed, Cut: 1, Asked: 3}}
	const its = "we have its log alone, a line for each step"
	for speaks, mine := range map[string]bool{"vllm": true, "": false, "engine": false} {
		got := printed(t, record.Head{Speaks: speaks}, rows, nil)
		flat := strings.ToLower(strings.ReplaceAll(got, "\n", " "))
		if strings.Contains(flat, its) != mine || strings.Contains(got, killNote) == mine {
			t.Errorf("%q:\n%s", speaks, got)
		}
	}
}
