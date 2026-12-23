package judge

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func TestHonestRecord(t *testing.T) {
	want := []Row{
		{Name: record.AloneAgain, Asked: 3},
		// 24 written, 8 calls, 16 read and 24 written in steps of 512.
		{Name: record.Together, Run: 1, Asked: 3, PerStep: 24 * 512 / (8*512 + 40.0)},
		{Name: record.Together, Run: 2, Asked: 3, PerStep: 24 * 512 / (8*512 + 40.0)},
		{Name: record.LowMemory, Asked: 3, Pushed: 2},
	}
	for _, name := range []string{record.Finished, record.Killed} {
		for _, cut := range cuts {
			want = append(want, Row{Name: name, Cut: cut, Asked: 3})
		}
	}
	if got := Table(honest()); !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

// oneToken is the honest record of a server with a largest step of 1.
func oneToken() record.Record {
	r := honest()
	for i := range r.Servers {
		r.Servers[i].LargestStep = 1
	}
	return r
}

func TestSentTogetherCalculatedApart(t *testing.T) {
	rows := Table(oneToken())
	for i, run := range []int{1, 2} {
		want := Row{Name: "sent together, calculated apart", Run: run, Asked: 3, PerCall: 3}
		if rows[1+i] != want {
			t.Errorf("got %+v, want %+v", rows[1+i], want)
		}
	}
}

// A run that cannot say keeps its name: a step of 1 is never called together.
func TestAMissingRunKeepsTheName(t *testing.T) {
	r := oneToken()
	r.Runs = slices.Delete(r.Runs, iSecond, iSecond+1)
	got := refusals(t, Table(r))
	want := map[string]Code{"sent together, calculated apart#1": Missing, "sent together, calculated apart#2": Missing}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// One server of step 1 beside an alone of step 512 is still not called together.
func TestOneRunOfStepOneIsNotCalledTogether(t *testing.T) {
	r := honest()
	server(&r, iSecond).LargestStep = 1
	got := refusals(t, Table(r))
	if want := (map[string]Code{"sent together, calculated apart#2": NoSettings}); !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Each of the two rows takes its name from its own run.
func TestTheFirstRunOfStepOne(t *testing.T) {
	r := honest()
	server(&r, iFirst).LargestStep = 1
	got := refusals(t, Table(r))
	if want := (map[string]Code{"sent together, calculated apart#1": NoSettings}); !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// server is the list entry of the server of one run.
func server(r *record.Record, run int) *record.Server {
	i := slices.IndexFunc(r.Servers, func(s record.Server) bool { return s.Start == r.Runs[run].Before.Start })
	return &r.Servers[i]
}

// change is a token of one answer made different. Positions count from 1.
func change(tokens []int, at ...int) []int {
	changed := slices.Clone(tokens)
	for _, position := range at {
		changed[position-1]++
	}
	return changed
}

func TestChangedAnswers(t *testing.T) {
	for _, c := range []struct {
		name  string
		row   int // in expected
		spoil func(r *record.Record)
		want  Row // Changed, First and Last
	}{
		{"first position", 1, func(r *record.Record) { a := &r.Runs[iFirst].Answers[0]; a.Tokens = change(a.Tokens, 1) }, Row{Changed: 1, First: 1, Last: 1}},
		{"middle position", 2, func(r *record.Record) { a := &r.Runs[iSecond].Answers[1]; a.Tokens = change(a.Tokens, 4) }, Row{Changed: 1, First: 4, Last: 4}},
		{"last position", 3, func(r *record.Record) { a := &r.Runs[iLow].Answers[2]; a.Tokens = change(a.Tokens, 8) }, Row{Changed: 1, First: 8, Last: 8}},
		{"the first of several differences", 1, func(r *record.Record) { a := &r.Runs[iFirst].Answers[0]; a.Tokens = change(a.Tokens, 3, 7) }, Row{Changed: 1, First: 3, Last: 3}},
		{"several answers", 1, func(r *record.Record) {
			answers := r.Runs[iFirst].Answers
			answers[0].Tokens, answers[1].Tokens, answers[2].Tokens = change(answers[0].Tokens, 5), change(answers[1].Tokens, 2), change(answers[2].Tokens, 7)
		}, Row{Changed: 3, First: 2, Last: 7}},
		{"answers in another order", 1, func(r *record.Record) {
			a := &r.Runs[iFirst].Answers[0]
			a.Tokens = change(a.Tokens, 6)
			slices.Reverse(r.Runs[iFirst].Answers)
		}, Row{Changed: 1, First: 6, Last: 6}},
		{"finished, right after the cut", 5, func(r *record.Record) { a := &r.Runs[iFinished4].Answers[0]; a.Tokens = change(a.Tokens, 1) }, Row{Changed: 1, First: 5, Last: 5}},
		{"finished, last position", 5, func(r *record.Record) { a := &r.Runs[iFinished4].Answers[0]; a.Tokens = change(a.Tokens, 4) }, Row{Changed: 1, First: 8, Last: 8}},
		{"killed, right after the cut", 8, func(r *record.Record) { a := &kill(r, 2).Rest; a.Tokens = change(a.Tokens, 1) }, Row{Changed: 1, First: 5, Last: 5}},
		{"killed, before the cut", 8, func(r *record.Record) { received(kill(r, 2), 3) }, Row{Changed: 1, First: 3, Last: 3}},
		{"killed, at the first position", 8, func(r *record.Record) { received(kill(r, 1), 1) }, Row{Changed: 1, First: 1, Last: 1}},
		{"killed, at the cut", 8, func(r *record.Record) { received(kill(r, 1), 4) }, Row{Changed: 1, First: 4, Last: 4}},
		{"killed, two answers", 8, func(r *record.Record) {
			received(kill(r, 1), 2)
			a := &kill(r, 3).Rest
			a.Tokens = change(a.Tokens, 4)
		}, Row{Changed: 2, First: 2, Last: 8}},
		// What arrived after the cut was never sent again, so it decides nothing.
		{"killed, extra token differs", 8, func(r *record.Record) { kill(r, 1).Received = change(kill(r, 1).Received, 5) }, Row{}},
	} {
		r := honest()
		c.spoil(&r)
		rows := Table(r)
		if got := refusals(t, rows); len(got) != 0 {
			t.Errorf("%s: refused %v", c.name, got)
			continue
		}
		for i, row := range rows {
			want := Row{}
			if i == c.row {
				want = c.want
			}
			if row.Changed != want.Changed || row.First != want.First || row.Last != want.Last {
				t.Errorf("%s: %s: changed %d at %d to %d, want %d at %d to %d", c.name, label(row),
					row.Changed, row.First, row.Last, want.Changed, want.First, want.Last)
			}
		}
	}
}

// received makes a kill and its second half as they are when the first server
// wrote another token at this position, up to the cut.
func received(k *record.Kill, at int) {
	k.Received = change(k.Received, at)
	k.Rest.Sent = slices.Concat(k.Rest.Sent[:len(k.Rest.Sent)-k.Cut], k.Received[:k.Cut])
}

func TestAloneAgainChanged(t *testing.T) {
	r := honest()
	a := &r.Runs[iAgain].Answers[1]
	a.Tokens = change(a.Tokens, 8)
	rows := Table(r)
	got := refusals(t, rows)
	if !slices.Equal(labels(rows), expected) || len(got) != len(expected) {
		t.Fatalf("got %v", got)
	}
	for name, code := range got {
		if code != ControlChanged {
			t.Errorf("%s: %q", name, code)
		}
	}
}
