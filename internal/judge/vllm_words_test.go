package judge

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Equal sums have not fallen, and each of the four alone shows it.
func TestSumsOfALogThatFell(t *testing.T) {
	equal := record.Steps{Lines: 5, Reads: 5, Context: 5, Next: 5}
	if fell(record.Steps{}, record.Steps{}) || fell(equal, equal) {
		t.Error("equal sums have fallen")
	}
	for name, field := range map[string]func(s *record.Steps) *int64{
		"lines": func(s *record.Steps) *int64 { return &s.Lines }, "reads": func(s *record.Steps) *int64 { return &s.Reads },
		"context": func(s *record.Steps) *int64 { return &s.Context }, "next": func(s *record.Steps) *int64 { return &s.Next },
	} {
		less := equal
		*field(&less)--
		if !fell(equal, less) {
			t.Errorf("%s: 1 less has not fallen", name)
		}
		below := equal
		*field(&below) = -1
		if !fell(below, equal) {
			t.Errorf("%s: below 0 before has not fallen", name)
		}
	}
}

// The sentences of vLLM's rules, pinned as TestEngineWords pins our engine's.
func TestVLLMWords(t *testing.T) {
	run := func(i int, spoil func(x *record.Run)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Runs[i]) }
	}
	// Kill 3 is that of question 1 at cut 4; its question has 2 tokens and 5 arrived.
	first4 := func(spoil func(s *record.Steps)) func(r *record.Record) {
		return func(r *record.Record) { spoil(&r.Kills[3].First.After) }
	}
	info := func(info string) func(r *record.Record) {
		return func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Info = info
			}
		}
	}
	const q1, alone = "question 1: ", "nothing to compare with: alone: "
	// That it was refused is no reason to make a run again: somebody must find the fault first.
	const lookInLog = "find out why in the server's log, then make the run again"
	const lookInIts = "find out why in its log, then make the run again"
	const elsewhere = q1 + "the server that was killed stands elsewhere in the file: " +
		"what its log held before the question is not known: make the run again"
	for _, c := range []struct {
		row   string
		spoil func(r *record.Record)
		want  string
	}{
		{first, run(iFirst, func(x *record.Run) { x.Before.Cached = -1 }), "a counter is below 0 before the run"},
		{first, run(iFirst, func(x *record.Run) { x.After.Lost = 1 }),
			"the file holds a number that this server does not say"},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps = nil }),
			"the file has no sums of the server's log: make the run again"},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Lines, x.After.Steps.Odd = 1007, 2 }),
			"1008 steps counted, the log has 1007 lines for them and 2 of them odd: a line is missing, doubled, cut off, " +
				"of another shape or of another server: " + lookInLog},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Reads = 0 }),
			"a sum of the server's log fell or is below 0: " + lookInLog},
		{first, run(iFirst, func(x *record.Run) { x.After.Cached = 1 }),
			"the server's counters of its prefix cache are not 0: turn the prefix cache off"},
		{first, func(r *record.Record) { r.Features = "" },
			alone + "the file does not name the processor's features: make the run on Linux on amd64, on a processor with avx2 or newer"},
		{first, func(r *record.Record) {
			for i := range r.Servers {
				r.Servers[i].Build = ""
			}
		}, alone + "the file does not say the server's build: make the run again"},
		{first, info("dtype=a"),
			alone + "the server's log does not say max_seq_len exactly once: start vLLM 0.36.0 with the flags of the command, " +
				"--max-num-batched-tokens 2048 and --no-async-scheduling among them"},
		{first, info("dtype=a max_seq_len=1 seed=0 enable_prefix_caching=False speculative_config=None " +
			"max_num_batched_tokens=1 async_scheduling=True"),
			alone + "the server says max_num_batched_tokens=1 and async_scheduling=True: " +
				"start it with --max-num-batched-tokens 2048 and --no-async-scheduling"},
		{first, info("dtype=a max_seq_len=1 seed=0 enable_prefix_caching=True speculative_config=None " +
			"max_num_batched_tokens=2048 async_scheduling=False"),
			alone + "the log does not say that the prefix cache is off: start vLLM with --no-enable-prefix-caching"},
		{first, info("dtype=a max_seq_len=1 seed=0 enable_prefix_caching=False speculative_config=x " +
			"max_num_batched_tokens=2048 async_scheduling=False"),
			alone + "the server guessed ahead: turn speculative decoding off"},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Reads += 2; x.After.Steps.Next -= 2 }),
			"the log has 5 reads for 3 questions and 0 push-outs, each of which gives one read: " +
				"a line is wrong, or somebody else used the server: " + lookInLog},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Next += 2 }),
			"24 tokens written, the log gives 3 from reads and 23 from later steps: it does not add up, " + lookInLog},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Context -= 2 }),
			"2 context tokens fewer than were read, although the log says that the prefix cache is off: " +
				"another cache gave them, or a line is wrong: " + lookInLog},
		{first, run(iFirst, func(x *record.Run) { x.After.Steps.Context += 2 }),
			"2 context tokens more than were read, although nobody was pushed out: " + lookInLog},
		{low, run(iLow, func(x *record.Run) { x.After.Steps.Context -= 30 - 18 }),
			"18 tokens lost in 2 push-outs, the longest question has 9: nobody is sure to have begun its answer: " +
				"raise -low-memory"},
		{low, run(iLow, func(x *record.Run) { x.After.Steps.Context -= 30 }),
			"0 tokens lost in 2 push-outs, the longest question has 9: nobody is sure to have begun its answer: " +
				"raise -low-memory"},
		{low, run(iLow, func(x *record.Run) { x.After.Steps.Context -= 30 + 1 }),
			"1 context tokens more than were read in 2 push-outs, each of which reads at least one more: " +
				"it does not add up, " + lookInLog},
		{low, run(iLow, func(x *record.Run) { x.After.Steps.Context += 35 - 30 }),
			"35 tokens lost in 2 push-outs: each can lose no more than a question of 9 tokens and an answer of 8: " +
				"it does not add up, " + lookInLog},
		{killed, func(r *record.Record) { r.Kills[3].First = nil },
			q1 + "the file has no sums of the log of the server that was killed: make the run again"},
		{killed, func(r *record.Record) { r.Kills[3].First.Before.Lines = 1 },
			q1 + "before the question, the log of the server that was killed did not stand where the file's last request to it left it, " +
				"or at nothing if there was none: something else was asked of it, or a reading is wrong: " + lookInIts},
		{killed, func(r *record.Record) { r.Kills[3].Start = r.Runs[iFinished4].Before.Start }, elsewhere},
		// Its own second half carries the mark, and no other does: it vouches for
		// nothing, and is not even asked whether it counts.
		{killed, func(r *record.Record) {
			other := *server(r, iAlone)
			other.Start = "own"
			r.Servers = append(r.Servers, other)
			r.Kills[3].Start, r.Kills[3].After.Start = "own", "own"
		}, elsewhere},
		{killed, first4(func(s *record.Steps) { s.Odd = 1 }),
			q1 + "a sum of the log of the killed server fell or is below 0, or it has an odd line: " + lookInIts},
		{killed, first4(func(s *record.Steps) { s.Reads = 2 }),
			q1 + "the killed server's log has 2 reads, we sent 1 question: " + lookInIts},
		{killed, first4(func(s *record.Steps) { s.Context = 1 }),
			q1 + "the killed server's log has only 1 context tokens for a question of 2: " +
				"a cache gave the others, or a line is wrong: " + lookInIts},
		{killed, first4(func(s *record.Steps) { s.Context = 3 }),
			q1 + "the killed server's log has 3 context tokens for a question of 2: " + lookInIts},
		{killed, first4(func(s *record.Steps) { s.Lines = 9 }),
			q1 + "the killed server's log has 9 steps and 4 tokens from later steps, not one for each step but the first: " + lookInIts},
		{killed, first4(func(s *record.Steps) { s.Lines, s.Next = 3, 2 }),
			q1 + "5 tokens arrived, the killed server's log has only 3 steps: " + lookInIts},
	} {
		r := vllmHonest()
		c.spoil(&r)
		got := "(no such row)"
		for _, row := range Table(r) {
			if label(row) == c.row {
				got = row.Refused
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.row, got, c.want)
		}
	}
}
