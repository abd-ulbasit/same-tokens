package judge

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
	"github.com/abd-ulbasit/same-tokens/internal/vllm"
)

func TestVLLMHonest(t *testing.T) {
	rows := Table(vllmHonest())
	if got := refusals(t, rows); len(got) != 0 || !slices.Equal(labels(rows), expected) {
		t.Fatalf("refused %v, rows %v", got, labels(rows))
	}
	for _, row := range rows {
		want := Row{Name: row.Name, Cut: row.Cut, Run: row.Run, Asked: 3}
		switch label(row) {
		case first, "together#2":
			want.PerStep = 3 // 24 tokens in 8 steps
		case low:
			want.Pushed = 2
		}
		if row != want {
			t.Errorf("%+v, want %+v", row, want)
		}
	}
}

// vllmCase is a spoiled run with what must come out of it.
func vllmCase(run int, label, name string, code Code, spoil func(r *record.Record, x *record.Run)) ruleCase {
	c := ruleCase{name: label + ": " + name, spoil: func(r *record.Record) { spoil(r, &r.Runs[run]) }}
	switch {
	case code == Counts:
	case run == iAlone:
		c.every = code
	case run == iAgain:
		c.every, c.control = code, true
	default:
		c.refused = one(label, code)
	}
	return c
}

// vllmRun are the rules of every run of vLLM, for one run.
func vllmRun(run int, label string) []ruleCase {
	var cases []ruleCase
	in := func(name string, code Code, spoil func(x *record.Run)) {
		cases = append(cases, vllmCase(run, label, name, code, func(_ *record.Record, x *record.Run) { spoil(x) }))
	}
	at := func(name string, code Code, spoil func(s *record.Server)) {
		cases = append(cases, vllmCase(run, label, name, code, func(r *record.Record, _ *record.Run) { spoil(server(r, run)) }))
	}
	in("a problem", Stopped, func(x *record.Run) { x.Problem = "the log lacks lines" })
	in("a question missing", Missing, func(x *record.Run) { x.Answers = x.Answers[:2] })
	in("an answer too short", WrongLength, func(x *record.Run) { x.Answers[1].Tokens = x.Answers[1].Tokens[1:] })
	in("two start marks", Restarted, func(x *record.Run) { x.After.Start = "other" })
	in("context tokens counted fell", Restarted, func(x *record.Run) { x.After.Read = x.Before.Read - 1 })
	for name, field := range map[string]func(c *record.Counters) *int64{
		"calls": func(c *record.Counters) *int64 { return &c.Calls },
		"read":  func(c *record.Counters) *int64 { return &c.Read }, "cached": func(c *record.Counters) *int64 { return &c.Cached },
		"written": func(c *record.Counters) *int64 { return &c.Written }, "pushed": func(c *record.Counters) *int64 { return &c.Pushed },
		"lost": func(c *record.Counters) *int64 { return &c.Lost }, "drafts": func(c *record.Counters) *int64 { return &c.Drafts },
	} {
		in(name+" below 0 before", Restarted, func(x *record.Run) { *field(&x.Before) = -1 })
		in(name+" far below 0 before", Restarted, func(x *record.Run) { *field(&x.Before) = math.MinInt64 })
	}
	in("cached in an answer", NotSaid, func(x *record.Run) { x.Answers[2].Cached = 1 })
	in("lost before", NotSaid, func(x *record.Run) { x.Before.Lost, x.After.Lost = 1, 1 })
	in("lost after", NotSaid, func(x *record.Run) { x.After.Lost = 1 })
	in("drafts before", NotSaid, func(x *record.Run) { x.Before.Drafts, x.After.Drafts = 1, 1 })
	in("drafts after", NotSaid, func(x *record.Run) { x.After.Drafts = 1 })
	at("a largest step", NotSaid, func(s *record.Server) { s.LargestStep = 2048 })
	at("shared memory", NotSaid, func(s *record.Server) { s.SharedMemory = true })
	at("streams", NotSaid, func(s *record.Server) { s.Streams = 1 })

	in("no log before", LogDiffers, func(x *record.Run) { x.Before.Steps = nil })
	in("no log after", LogDiffers, func(x *record.Run) { x.After.Steps = nil })
	in("a line lacking since the start", LogDiffers, func(x *record.Run) { x.Before.Steps.Lines-- })
	in("a line too many at the start", LogDiffers, func(x *record.Run) { x.Before.Steps.Lines++ })
	in("a line lacking", LogDiffers, func(x *record.Run) { x.After.Steps.Lines-- })
	in("a line doubled", LogDiffers, func(x *record.Run) { x.After.Steps.Lines++ })
	in("an odd line before", LogDiffers, func(x *record.Run) { x.Before.Steps.Odd = 1 })
	in("an odd line after", LogDiffers, func(x *record.Run) { x.After.Steps.Odd = 1 })
	in("odd lines below 0", LogDiffers, func(x *record.Run) { x.After.Steps.Odd = -1 })
	in("reads below 0 before", LogDiffers, func(x *record.Run) { x.Before.Steps.Reads = -1; x.After.Steps.Reads -= 1001 })
	in("context below 0 before", LogDiffers, func(x *record.Run) { x.Before.Steps.Context = -1; x.After.Steps.Context -= 1001 })
	in("next below 0 before", LogDiffers, func(x *record.Run) { x.Before.Steps.Next = -1; x.After.Steps.Next -= 1001 })
	// The difference of these would wrap around to a number above 0.
	in("reads far below", LogDiffers, func(x *record.Run) { x.After.Steps.Reads = math.MinInt64 })
	in("context far below", LogDiffers, func(x *record.Run) { x.After.Steps.Context = math.MinInt64 })
	in("next far below", LogDiffers, func(x *record.Run) { x.After.Steps.Next = math.MinInt64 })

	in("cached before", Cached, func(x *record.Run) { x.Before.Cached, x.After.Cached = 1, 1 })
	in("cached after", Cached, func(x *record.Run) { x.After.Cached = 1 })
	cases = append(cases, vllmCase(run, label, "server not in the list", NoSettings,
		func(_ *record.Record, x *record.Run) { x.Before.Start, x.After.Start = "gone", "gone" }))
	in("one token read too many", OtherTraffic, func(x *record.Run) { x.After.Read++ })
	in("one token written too few", OtherTraffic, func(x *record.Run) { x.After.Written-- })
	in("a read more in the log", LogDiffers, func(x *record.Run) { x.After.Steps.Reads++; x.After.Steps.Next-- })
	in("a read less in the log", LogDiffers, func(x *record.Run) { x.After.Steps.Reads--; x.After.Steps.Next++ })
	in("a token more in the steps", LogDiffers, func(x *record.Run) { x.After.Steps.Next++ })
	in("a token less in the steps", LogDiffers, func(x *record.Run) { x.After.Steps.Next-- })
	at("another memory", Counts, func(s *record.Server) { s.Memory = 7 })
	return cases
}

func TestVLLMEveryRun(t *testing.T) {
	for run, label := range map[int]string{iAlone: record.Alone, iAgain: again, iFirst: first, iLow: low, iFinished4: finished} {
		check(t, vllmHonest, vllmRun(run, label))
	}
}

// Where nobody may be pushed out, every token is calculated exactly once.
func TestVLLMExact(t *testing.T) {
	for run, label := range map[int]string{iAlone: record.Alone, iAgain: again, iFirst: first, iFinished4: finished} {
		x := func(name string, code Code, spoil func(x *record.Run)) ruleCase {
			return vllmCase(run, label, name, code, func(_ *record.Record, r *record.Run) { spoil(r) })
		}
		check(t, vllmHonest, []ruleCase{
			x("one context token fewer", Cached, func(x *record.Run) { x.After.Steps.Context-- }),
			x("one context token more", Uncounted, func(x *record.Run) { x.After.Steps.Context++ }),
			x("pushed out, and read again", PushedOut, func(x *record.Run) {
				x.After.Pushed++
				x.After.Steps.Reads++
				x.After.Steps.Next--
				x.After.Steps.Context += 50
			}),
			x("a push-out without its read", LogDiffers, func(x *record.Run) { x.After.Pushed++ }),
		})
	}
}

func TestVLLMTogether(t *testing.T) {
	x := func(name string, code Code, steps int64) ruleCase {
		return vllmCase(iFirst, first, name, code, func(_ *record.Record, x *record.Run) {
			x.After.Calls, x.After.Steps.Lines = x.Before.Calls+steps, x.Before.Calls+steps
		})
	}
	check(t, vllmHonest, []ruleCase{
		x("as few steps as an answer has tokens", Counts, length),
		x("one step fewer", NotTogether, length-1),
		x("2 tokens in a step", Counts, 12),
		x("less than 2 in a step", NotTogether, 13),
	})
}

// 2 push-outs, the longest question has 9 tokens and an answer 8: more than 18
// tokens lost, and at most 34.
func TestVLLMLowMemory(t *testing.T) {
	x := func(name string, code Code, spoil func(x *record.Run)) ruleCase {
		return vllmCase(iLow, low, name, code, func(_ *record.Record, r *record.Run) { spoil(r) })
	}
	of := func(name string, code Code, more int64) ruleCase {
		return x(name, code, func(x *record.Run) { x.After.Steps.Context += more - 30 })
	}
	check(t, vllmHonest, []ruleCase{
		of("9 lost in each", PushedTooEarly, 18),
		of("a little more than 9", Counts, 19),
		of("17 lost in each", Counts, 34),
		of("a little more than 17", Uncounted, 35),
		of("nothing lost", PushedTooEarly, 0),
		// Two were read again, so with 2 fewer lost the log has as many context
		// tokens as were read, and with 3 fewer it lacks one that was read.
		of("as many context tokens as read", PushedTooEarly, -2),
		of("a context token fewer than read", Cached, -3),
		x("no context tokens at all", Cached, func(x *record.Run) { x.After.Steps.Context = x.Before.Steps.Context }),
		x("the most context tokens there are", Uncounted, func(x *record.Run) { x.After.Steps.Context = math.MaxInt64 }),
		x("nobody pushed out", NotPushedOut, func(x *record.Run) {
			x.After.Pushed = x.Before.Pushed
			x.After.Steps.Reads -= 2
			x.After.Steps.Next += 2
		}),
		x("a push-out that only the counter has", LogDiffers, func(x *record.Run) { x.After.Pushed++ }),
		x("a read that only the log has", LogDiffers, func(x *record.Run) { x.After.Steps.Reads++; x.After.Steps.Next-- }),
	})
}

// What the log must say the server was started with.
func TestVLLMSettings(t *testing.T) {
	info := func(run int, old, new string) func(r *record.Record) {
		return func(r *record.Record) {
			s := server(r, run)
			if !strings.Contains(s.Info, old) {
				t.Fatalf("no %q in %q", old, s.Info)
			}
			s.Info = strings.Replace(s.Info, old, new, 1)
		}
	}
	// Every server alike, so that only what is said can be wrong.
	all := func(old, new string) func(r *record.Record) {
		return func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Info = strings.Replace(r.Servers[i].Info, old, new, 1)
			}
		}
	}
	cases := []ruleCase{
		{name: "no features", spoil: func(r *record.Record) { r.Features = "" }, every: NoSettings},
		{name: "no build", spoil: func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Build = ""
			}
		}, every: NoSettings},
		{name: "one server with another build", spoil: func(r *record.Record) { server(r, iFirst).Build = "vLLM v0.0.1" },
			refused: one(first, NoSettings)},
		{name: "one server with another seed", spoil: info(iFirst, "seed=0", "seed=1"), refused: one(first, NoSettings)},
		{name: "another format everywhere", spoil: all("torch.float32", "torch.bfloat16")},
	}
	said := func(name string, code Code, old, new string) {
		cases = append(cases, ruleCase{name: name, spoil: all(old, new), every: code})
	}
	for _, word := range strings.Fields(vllmInfo) {
		key, _, _ := strings.Cut(word, "=")
		said(key+" missing", NoSettings, word, "")
		said(key+" empty", NoSettings, word, key+"=")
		said(key+" twice", NoSettings, word, word+" "+word)
		said(key+" under another name", NoSettings, word, "x"+word)
	}
	said("1 token in a step", NoSettings, "tokens=2048", "tokens=1")
	said("a step of 2049", NoSettings, "tokens=2048", "tokens=2049")
	said("guessing ahead by one step", NoSettings, "async_scheduling=False", "async_scheduling=True")
	said("a prefix cache", Cached, "caching=False", "caching=True")
	said("drafts", Drafts, "config=None", "config=SpeculativeConfig(method='draft')")
	// What the log says of the settings comes before the traffic: the numbers of
	// a server that was started another way explain nothing. The run "alone" is the
	// one to spoil, because when it is refused, its reason is that of every row.
	for name, c := range map[string]struct {
		spoil func(r *record.Record)
		code  Code
	}{
		"no features":        {func(r *record.Record) { r.Features = "" }, NoSettings},
		"a prefix cache":     {all("caching=False", "caching=True"), Cached},
		"guessing by drafts": {all("config=None", "config=SpeculativeConfig(method='draft')"), Drafts},
	} {
		cases = append(cases, ruleCase{name: name + " and other traffic", spoil: func(r *record.Record) {
			c.spoil(r)
			r.Runs[iAlone].After.Read++
		}, every: c.code})
	}
	check(t, vllmHonest, cases)
}

// Tokens that were read and not calculated came from somewhere: that is the
// reason, also where somebody was pushed out.
func TestVLLMContextTokensFewerThanRead(t *testing.T) {
	r := vllmHonest()
	r.Runs[iLow].After.Steps.Context -= 40 // 32 more than read, before
	row := Table(r)[3]
	if want := "8 context tokens fewer than were read, although the log says that the prefix cache is off: another cache gave them, or a line is wrong: find out why in the server's log, then make the run again"; row.Code != Cached || row.Refused != want {
		t.Errorf("%q %q, want %q", row.Code, row.Refused, want)
	}
}

// One run stored twice would count as two.
func TestVLLMTwoRunsThatOverlap(t *testing.T) {
	r := vllmHonest()
	r.Runs[iSecond] = r.Runs[iFirst]
	rows := Table(r)
	if got := refusals(t, rows); len(got) != 1 || got["together#2"] != Missing || !strings.Contains(rows[2].Refused, "overlap") {
		t.Errorf("refused %v, %q", got, rows[2].Refused)
	}
}

// Each kind's list, and what a kind with no rules for the tokens lost gets.
func TestVLLMKind(t *testing.T) {
	if got := kinds[vllm.Kind.Name].unsaid; !slices.Equal(got, vllm.Kind.Unsaid) {
		t.Errorf("unsaid %q, the tool writes %q", got, vllm.Kind.Unsaid)
	}
	list := func(name string, unsaid ...string) ruleCase {
		return ruleCase{name: name, spoil: func(r *record.Record) { r.Unsaid = unsaid }, every: NotSaid, control: true}
	}
	all := vllm.Kind.Unsaid
	check(t, vllmHonest, []ruleCase{
		list("no list"), list("one left out", all[1:]...), list("one more", append(slices.Clone(all), "Read")...),
		list("our engine's", "Cached", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"),
		list("another order", "Lost", "CachedEach", "Drafts", "LargestStep", "SharedMemory", "Streams"),
	})
}

func TestNoRulesForTheTokensLost(t *testing.T) {
	made := kinds["vllm"]
	made.low = nil
	kinds["made up"] = made
	defer delete(kinds, "made up")
	check(t, vllmHonest, []ruleCase{{name: "a made-up kind", spoil: func(r *record.Record) { r.Speaks = "made up" },
		refused: one(low, NotSaid)}})
}
