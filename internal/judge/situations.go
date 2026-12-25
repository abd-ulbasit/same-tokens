package judge

import (
	"cmp"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func (b base) finished(row Row) (Row, *refusal) {
	at, why := onlyRuns(b.record, record.Finished, row.Cut, 1)
	if why != nil {
		return row, why
	}
	var want []record.Answer
	for _, a := range b.alone {
		sent := slices.Concat(a.Sent, a.Tokens[:row.Cut])
		want = append(want, record.Answer{Question: a.Question, Sent: sent})
	}
	s := b.subject(at[0], want, row.Cut)
	if why := firstRefusal(s, b.oneAtATime()...); why != nil {
		return row, why
	}
	why = b.compare(&row, s.run.Answers, row.Cut)
	return row, why
}

func (b base) together(row Row) (Row, *refusal) {
	at, why := onlyRuns(b.record, record.Together, 0, 2)
	if why != nil {
		return row, why
	}
	s := b.subject(at[row.Run-1], b.alone, 0)
	run := s.run
	after := slices.Concat([]rule{pushedOut}, b.kind.exact, b.kind.together)
	if why := firstRefusal(s, b.all(after...)...); why != nil {
		return row, why
	}
	written, calls := run.After.Written-run.Before.Written, run.After.Calls-run.Before.Calls
	switch {
	case b.record.Speaks != "":
		// A server that counts its steps: no estimate is needed.
		row.PerStep = float64(written) / float64(calls)
	case s.server.LargestStep == 1:
		row.PerCall = float64(written) / float64(calls)
	default:
		// For show only; notTogether decides in whole numbers. Multiplied out, so
		// that exactly 2 is shown as 2.
		step, calculated := float64(s.server.LargestStep), written+run.After.Read-run.Before.Read
		row.PerStep = float64(written) * step / (float64(calls)*step + float64(calculated))
	}
	why = b.compare(&row, run.Answers, 0)
	return row, why
}

// noSettings is what requests per step need from the log: the largest step, and
// one memory shared by all requests, or a step can take one token more.
func noSettings(s subject) *refusal {
	if s.server.LargestStep < 1 || !s.server.SharedMemory || s.server.Streams != 1 {
		return refuse(NoSettings, "the log must show the largest step, one shared memory and 1 stream: start llama.cpp with -kvu -lv 4")
	}
	return nil
}

// notTogether asks for 2 requests in each step, at least:
//
//	written / (calls + calculated / largest step) >= 2
//
// With a largest step of 1 two requests in a step are impossible, and it asks for
// 2 tokens written per call instead. It comes after pushedOut, so nothing was
// lost and calculated is read + written.
//
// A request writes at most one token per call, so there are at least as many
// calls as an answer has tokens. Fewer cannot be, and would flatter the formula.
// This also keeps requests per step at or below the number of questions:
// written / calls is then at most written / length.
func notTogether(s subject) *refusal {
	a, b := s.run.After, s.run.Before
	calls, written := a.Calls-b.Calls, a.Written-b.Written
	step := int64(s.server.LargestStep)
	// First, so that nothing below can overflow or divide by 0.
	together := calls >= int64(s.length) && calls <= written/2
	if together && step > 1 {
		// The same as: written - 2*calls >= 2*calculated/step, rounded up.
		twice := 2 * (a.Read - b.Read + written)
		need := twice / step
		if twice%step != 0 {
			need++
		}
		together = written-2*calls >= need
	}
	if !together {
		return refuse(NotTogether, "%d tokens written in %d calls with a largest step of %d: the requests were not served together", written, calls, step)
	}
	return nil
}

func (b base) lowMemory(row Row) (Row, *refusal) {
	at, why := onlyRuns(b.record, record.LowMemory, 0, 1)
	if why != nil {
		return row, why
	}
	if b.kind.low == nil {
		return row, refuse(NotSaid, "this server does not say the tokens a push-out lost, and the judge has no other way to know them")
	}
	s := b.subject(at[0], b.alone, 0)
	longest := len(slices.MaxFunc(b.alone, func(x, y record.Answer) int { return cmp.Compare(len(x.Sent), len(y.Sent)) }).Sent)
	if why := firstRefusal(s, b.all(b.kind.low(longest)...)...); why != nil {
		return row, why
	}
	row.Pushed = s.run.After.Pushed - s.run.Before.Pushed
	why = b.compare(&row, s.run.Answers, 0)
	return row, why
}

func notPushedOut(s subject) *refusal {
	if s.run.After.Pushed == s.run.Before.Pushed {
		return refuse(NotPushedOut, "nobody was pushed out: lower -low-memory")
	}
	return nil
}

// pushedTooEarly wants the tokens lost per push to be, on average, more than the
// longest question has. Then at least one request had begun its answer.
func pushedTooEarly(longest int) rule {
	return func(s subject) *refusal {
		pushed, lost := s.run.After.Pushed-s.run.Before.Pushed, s.run.After.Lost-s.run.Before.Lost
		if !moreEach(lost, pushed, longest) {
			return refuse(PushedTooEarly, "%d tokens lost in %d push-outs, the longest question has %d: nobody is sure to have begun its answer",
				lost, pushed, longest)
		}
		return nil
	}
}

// moreEach says that total, shared among the push-outs, is more than longest.
func moreEach(total, pushed int64, longest int) bool {
	// Divided, not multiplied: pushed * longest could overflow.
	whole, rest := total/pushed, total%pushed
	return whole > int64(longest) || whole == int64(longest) && rest != 0
}
