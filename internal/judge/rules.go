package judge

import (
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

type refusal struct {
	code  Code
	words string
}

// subject is a run with what it is held against. The second half of a kill is
// one too: a run of one question.
type subject struct {
	run    record.Run
	want   []record.Answer // the questions asked, and what had to be sent for each
	cut    int
	length int
	server record.Server
	known  bool // the run's server is in the list
	alone  record.Server
}

func (b base) subject(run record.Run, want []record.Answer, cut int) subject {
	s := subject{run: run, want: want, cut: cut, length: b.record.Length, alone: b.server}
	s.server, s.known = findServer(b.record, run.Before.Start)
	return s
}

// A rule returns why the run cannot count, or nil.
type rule func(s subject) *refusal

// everyRun are the rules of every run, the most basic reason first: the order
// here decides which code comes out when more than one rule fails. A situation
// adds its own rules after these.
//
// A run that stopped comes before what it then lacks, or the time limit would
// never be said. What made the counts of tokens wrong (cache, drafts, a restart)
// comes before the counts.
func everyRun() []rule {
	return []rule{stopped, missing, wrongLength, cached, drafts, restarted, noServer, otherTraffic}
}

func firstRefusal(s subject, rules ...rule) *refusal {
	for _, r := range rules {
		if why := r(s); why != nil {
			return why
		}
	}
	return nil
}

func stopped(s subject) *refusal {
	if s.run.Problem != "" {
		return refuse(Stopped, "the run stopped early: %s", s.run.Problem)
	}
	return nil
}

func missing(s subject) *refusal {
	if len(s.want) == 0 || len(s.run.Answers) != len(s.want) {
		return refuse(Missing, "%d answers, not one for each question: make the run again", len(s.run.Answers))
	}
	for _, w := range s.want {
		i := slices.IndexFunc(s.run.Answers, func(a record.Answer) bool { return a.Question == w.Question })
		if i < 0 || len(w.Sent) == 0 || !slices.Equal(s.run.Answers[i].Sent, w.Sent) {
			return refuse(Missing, "question %d: no answer to the tokens that had to be sent: make the run again", w.Question)
		}
	}
	return nil
}

func wrongLength(s subject) *refusal {
	for _, a := range s.run.Answers {
		// A length of 0 would make every answer the same.
		if s.length < 1 || len(a.Tokens) != s.length-s.cut {
			return refuse(WrongLength, "question %d: %d new tokens, want %d", a.Question, len(a.Tokens), s.length-s.cut)
		}
	}
	return nil
}

func cached(s subject) *refusal {
	fromCache := s.run.After.Cached > s.run.Before.Cached
	for _, a := range s.run.Answers {
		fromCache = fromCache || a.Cached != 0
	}
	if fromCache {
		return refuse(Cached, "the server took tokens from its cache: turn the prompt cache off")
	}
	return nil
}

// drafts refuses a server that ever guessed ahead, also before this run: then a
// request can write more than one token per step, and calls say too much.
func drafts(s subject) *refusal {
	if s.run.After.Drafts != 0 {
		return refuse(Drafts, "the server guessed ahead: turn speculative decoding off")
	}
	return nil
}

func restarted(s subject) *refusal {
	a, b := s.run.After, s.run.Before
	fell := a.Calls < b.Calls || a.Read < b.Read || a.Cached < b.Cached || a.Written < b.Written ||
		a.Pushed < b.Pushed || a.Lost < b.Lost || a.Drafts < b.Drafts
	if a.Start != b.Start || fell {
		return refuse(Restarted, "the counters are not from one start of the server: it restarted or was replaced")
	}
	return nil
}

// noServer refuses a run whose server's settings are not known, or are not those
// of the server that answered alone: then two settings would be compared.
func noServer(s subject) *refusal {
	if !s.known {
		return refuse(NoSettings, "the server of this run is not in the list of servers: make the run again")
	}
	other := s.server
	other.Start, other.Memory = s.alone.Start, s.alone.Memory
	if other != s.alone {
		return refuse(NoSettings, "the server's log does not show the same build and settings as alone")
	}
	return nil
}

// otherTraffic holds the server's counts against ours. Ours are never 0 here,
// because every question has a token and every answer too.
func otherTraffic(s subject) *refusal {
	var read, written int64
	for _, a := range s.run.Answers {
		read += int64(len(a.Sent))
		written += int64(len(a.Tokens))
	}
	gotRead, gotWritten := s.run.After.Read-s.run.Before.Read, s.run.After.Written-s.run.Before.Written
	if gotRead != read || gotWritten != written {
		return refuse(OtherTraffic, "the server read %d and wrote %d tokens, we sent %d and got %d: nobody else may use it",
			gotRead, gotWritten, read, written)
	}
	return nil
}

// newServer is the rule of the control: asked again of the same server, an
// answer could repeat for reasons that say nothing about the others.
func newServer(s subject) *refusal {
	if s.server.Start == s.alone.Start {
		return refuse(SameStart, "the server is the one that answered alone: start a new one")
	}
	return nil
}

func notAlone(s subject) *refusal {
	calls, written := s.run.After.Calls-s.run.Before.Calls, s.run.After.Written-s.run.Before.Written
	if calls < written {
		return refuse(NotAlone, "%d calls for %d tokens: something ran beside it", calls, written)
	}
	return nil
}

func pushedOut(s subject) *refusal {
	if s.run.After.Pushed != s.run.Before.Pushed || s.run.After.Lost != s.run.Before.Lost {
		return refuse(PushedOut, "a request was pushed out although there should be room: give the server more memory")
	}
	return nil
}
