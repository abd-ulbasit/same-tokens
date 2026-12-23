package judge

import (
	"flag"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

var seed = flag.Uint64("seed", 0, "seed of the random test; 0 picks one")

// spoils each change one run or one kill at a random place, and say what the row
// of it must then show: a code, or the position of the changed answer.
var runSpoils = []func(rng *rand.Rand, r *record.Record, x *record.Run, q int) (code Code, position int){
	func(rng *rand.Rand, _ *record.Record, x *record.Run, q int) (Code, int) {
		at := rng.IntN(len(x.Answers[q].Tokens))
		x.Answers[q].Tokens = change(x.Answers[q].Tokens, at+1)
		return Counts, len(x.Answers[q].Sent) - len(question(x.Answers[q].Question)) + at + 1
	},
	func(_ *rand.Rand, _ *record.Record, x *record.Run, _ int) (Code, int) {
		x.Problem = "time limit"
		return Stopped, 0
	},
	func(_ *rand.Rand, _ *record.Record, x *record.Run, q int) (Code, int) {
		x.Answers = slices.Delete(slices.Clone(x.Answers), q, q+1)
		return Missing, 0
	},
	func(rng *rand.Rand, _ *record.Record, x *record.Run, q int) (Code, int) {
		x.Answers[q].Tokens = x.Answers[q].Tokens[:rng.IntN(len(x.Answers[q].Tokens))]
		return WrongLength, 0
	},
	func(rng *rand.Rand, _ *record.Record, x *record.Run, _ int) (Code, int) {
		x.After.Read += int64(1 + rng.IntN(100))
		return OtherTraffic, 0
	},
	func(rng *rand.Rand, _ *record.Record, x *record.Run, q int) (Code, int) {
		x.Answers[q].Cached = 1 + rng.IntN(100)
		return Cached, 0
	},
	func(_ *rand.Rand, _ *record.Record, x *record.Run, _ int) (Code, int) {
		x.After.Start = "another"
		return Restarted, 0
	},
}

var killSpoils = []func(rng *rand.Rand, k *record.Kill) (code Code, position int){
	func(rng *rand.Rand, k *record.Kill) (Code, int) {
		at := rng.IntN(len(k.Rest.Tokens))
		k.Rest.Tokens = change(k.Rest.Tokens, at+1)
		return Counts, k.Cut + at + 1
	},
	func(rng *rand.Rand, k *record.Kill) (Code, int) {
		at := 1 + rng.IntN(k.Cut)
		received(k, at)
		return Counts, at
	},
	func(_ *rand.Rand, k *record.Kill) (Code, int) { k.Signal = 0; return NotKilled, 0 },
	func(_ *rand.Rand, k *record.Kill) (Code, int) { k.PortClosed = false; return StillAnswers, 0 },
	func(_ *rand.Rand, k *record.Kill) (Code, int) { k.Final = true; return KilledTooLate, 0 },
	func(rng *rand.Rand, k *record.Kill) (Code, int) {
		at := rng.IntN(len(k.Counts))
		k.Counts = change(k.Counts, at+1)
		return LostToken, 0
	},
}

// spoilSomething changes one thing at random and returns the row it belongs to.
func spoilSomething(rng *rand.Rand, r *record.Record) (row int, code Code, position int) {
	if rng.IntN(2) == 0 {
		k := rng.IntN(len(r.Kills))
		code, position = killSpoils[rng.IntN(len(killSpoils))](rng, &r.Kills[k])
		return 7 + slices.Index(cuts, r.Kills[k].Cut), code, position
	}
	run := iFirst + rng.IntN(len(r.Runs)-iFirst) // the two alone runs decide every row
	code, position = runSpoils[rng.IntN(len(runSpoils))](rng, r, &r.Runs[run], rng.IntN(3))
	return run - 1, code, position
}

func TestRandomChanges(t *testing.T) {
	used := *seed
	if used == 0 {
		used = rand.Uint64()
	}
	t.Logf("seed %d; repeat with: go test ./internal/judge -run Random -seed %d", used, used)
	for i := range uint64(1000) {
		spoilt, same := honest(), honest()
		row, code, position := spoilSomething(rand.New(rand.NewPCG(used, i)), &spoilt)
		spoilSomething(rand.New(rand.NewPCG(used, i)), &same)

		rows := Table(spoilt)
		if !reflect.DeepEqual(Table(spoilt), rows) {
			t.Fatalf("seed %d, round %d: two calls gave different rows", used, i)
		}
		if !reflect.DeepEqual(spoilt, same) {
			t.Fatalf("seed %d, round %d: Table changed its input", used, i)
		}
		if len(rows) != len(expected) {
			t.Fatalf("seed %d, round %d: rows %v", used, i, labels(rows))
		}
		for n, got := range rows {
			want := Row{}
			if n == row {
				want = Row{Code: code, First: position, Last: position, Changed: min(position, 1)}
			}
			if got.Code != want.Code || got.Changed != want.Changed || got.First != want.First || got.Last != want.Last {
				t.Fatalf("seed %d, round %d: %s: %q, changed %d at %d to %d, want %+v",
					used, i, label(got), got.Code, got.Changed, got.First, got.Last, want)
			}
		}
	}
}
