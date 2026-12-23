package judge

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// arrived sets what a kill got, one token in each event.
func arrived(k *record.Kill, n int) {
	k.Received, k.Counts = nil, nil
	for i := range n {
		token := 9
		if all := answer(k.Question); i < len(all) {
			token = all[i]
		}
		k.Received, k.Counts = append(k.Received, token), append(k.Counts, i+1)
	}
}

func TestKill(t *testing.T) {
	var cases []ruleCase
	add := func(name string, code Code, spoil func(r *record.Record, k *record.Kill)) {
		c := ruleCase{name: name, spoil: func(r *record.Record) { spoil(r, kill(r, 2)) }}
		if code != Counts {
			c.refused = one(killed, code)
		}
		cases = append(cases, c)
	}
	add("nothing after the cut", Counts, func(_ *record.Record, k *record.Kill) { arrived(k, 4) })
	add("one token short of the cut", Missing, func(_ *record.Record, k *record.Kill) { arrived(k, 3) })
	add("one token short of the end", Counts, func(_ *record.Record, k *record.Kill) { arrived(k, length-1) })
	add("every token", KilledTooLate, func(_ *record.Record, k *record.Kill) { arrived(k, length) })
	add("more than every token", KilledTooLate, func(_ *record.Record, k *record.Kill) { arrived(k, length+1) })
	add("a final event", KilledTooLate, func(_ *record.Record, k *record.Kill) { k.Final = true })
	add("every token in one event", KilledTooLate, func(_ *record.Record, k *record.Kill) { arrived(k, length); k.Counts = []int{length} })
	add("another signal", NotKilled, func(_ *record.Record, k *record.Kill) { k.Signal = 15 })
	add("ended without a signal", NotKilled, func(_ *record.Record, k *record.Kill) { k.Signal = -1 })
	add("died early", NotKilled, func(_ *record.Record, k *record.Kill) {
		arrived(k, 2)
		k.Signal, k.Problem = 0, "the stream ended"
	})
	add("no signal, nothing arrived", NotKilled, func(_ *record.Record, k *record.Kill) { arrived(k, 0); k.Signal = 0 })
	add("never started", Stopped, func(_ *record.Record, k *record.Kill) {
		*k = record.Kill{Question: 2, Cut: 4, Problem: "time limit"}
	})
	add("still answers", StillAnswers, func(_ *record.Record, k *record.Kill) { k.PortClosed = false })
	add("still answers, so no second server", StillAnswers, func(_ *record.Record, k *record.Kill) { k.PortClosed, k.Problem = false, "port busy" })
	add("a problem", Stopped, func(_ *record.Record, k *record.Kill) { k.Problem = "time limit" })
	add("cached before the kill", Cached, func(_ *record.Record, k *record.Kill) { k.Cached = 1 })
	add("a count too high", LostToken, func(_ *record.Record, k *record.Kill) { k.Counts = change(k.Counts, 2) })
	add("the last count too high", LostToken, func(_ *record.Record, k *record.Kill) { k.Counts = change(k.Counts, 5) })
	add("every second token lost", LostToken, func(_ *record.Record, k *record.Kill) { arrived(k, 2); k.Counts = []int{2, 4} })
	add("a count missing", LostToken, func(_ *record.Record, k *record.Kill) { k.Counts = k.Counts[:4] })
	add("a count too many", LostToken, func(_ *record.Record, k *record.Kill) { k.Counts = append(k.Counts, 6) })
	add("same start mark", SameStart, func(_ *record.Record, k *record.Kill) { k.Before.Start, k.After.Start = k.Start, k.Start })
	add("same start mark, listed for both servers", SameStart, func(r *record.Record, k *record.Kill) {
		k.Before.Start, k.After.Start = k.Start, k.Start
		both, _ := findServer(*r, k.Start)
		r.Servers = append(r.Servers, both)
	})
	add("killed server not in the list", NoSettings, func(_ *record.Record, k *record.Kill) { k.Start = "gone" })
	add("second server not in the list", NoSettings, func(_ *record.Record, k *record.Kill) { k.Before.Start, k.After.Start = "gone", "gone" })
	add("one server killed twice", SameStart, func(r *record.Record, k *record.Kill) { k.Start = kill(r, 1).Start })
	add("another question after it", Missing, func(_ *record.Record, k *record.Kill) { k.Rest.Question = 1 })
	add("another question sent", Missing, func(_ *record.Record, k *record.Kill) { k.Rest.Sent = change(k.Rest.Sent, 1) })
	add("another first part sent", Missing, func(_ *record.Record, k *record.Kill) { k.Rest.Sent = change(k.Rest.Sent, 9) })
	add("extra token sent", Missing, func(_ *record.Record, k *record.Kill) { k.Rest.Sent = append(slices.Clone(k.Rest.Sent), answer(2)[4]) })
	add("second half too short", WrongLength, func(_ *record.Record, k *record.Kill) { k.Rest.Tokens = k.Rest.Tokens[1:] })
	add("second half cached", Cached, func(_ *record.Record, k *record.Kill) { k.Rest.Cached = 1 })
	add("second half drafts", Drafts, func(_ *record.Record, k *record.Kill) { k.After.Drafts = 1 })
	add("second half restarted", Restarted, func(_ *record.Record, k *record.Kill) { k.After.Start = "other" })
	add("second half, other traffic", OtherTraffic, func(_ *record.Record, k *record.Kill) { k.After.Read++ })
	add("second half, not alone", NotAlone, func(_ *record.Record, k *record.Kill) { k.After.Calls-- })
	add("second half, more calls", Counts, func(_ *record.Record, k *record.Kill) { k.After.Calls++ })
	add("second half, pushed out", PushedOut, func(_ *record.Record, k *record.Kill) { k.After.Pushed++ })
	check(t, honest, cases)
}

// A second server of one kill may be the one that is killed next.
func TestServerUsedAgainAfterAKill(t *testing.T) {
	r := honest()
	k := kill(&r, 2)
	k.Start = kill(&r, 1).Before.Start
	if got := refusals(t, Table(r)); len(got) != 0 {
		t.Errorf("refused %v", got)
	}
}

// The control is on a new server, or it shows nothing.
func TestAloneAgainOnTheSameServer(t *testing.T) {
	check(t, honest, []ruleCase{{name: "same server", spoil: func(r *record.Record) {
		onServerOf(r, iAgain, iAlone, 0)
	}, every: SameStart, control: true}})
}
