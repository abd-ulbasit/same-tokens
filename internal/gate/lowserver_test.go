package gate

import (
	"fmt"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// onLittle puts a run, or a kill, on the server of the run with little memory.
func onLittle(run int) func(*record.Record) {
	return func(r *record.Record) { r.Runs[run].Before.Start = r.Runs[iLow].Before.Start }
}

func firstHalfOnLittle(r *record.Record) { r.Kills[0].Start = r.Runs[iLow].Before.Start }

func secondHalfOnLittle(r *record.Record) {
	r.Kills[len(r.Kills)-1].Before.Start = r.Runs[iLow].Before.Start
}

const (
	onIt      = "is on the server with little memory"
	firstKill = "the kill of question 1, cut 32, " + onIt
)

// Where the first "finished" run is in an honest record.
const iFinished = 5

func TestLittleServer(t *testing.T) {
	t.Parallel()
	last := func(cut int) string { return fmt.Sprintf("the kill of question 48, cut %d, %s", cut, onIt) }
	run(t, perFile, []planted{
		{"a finished run", "mac", inRecord("f16-one", onLittle(iFinished)),
			[]string{f16 + `the run "finished by a new request", cut 32, ` + onIt}},
		{"a together run", "mac", inRecord("f16-one", onLittle(iFirst)),
			[]string{f16 + `the run "together", cut 0, ` + onIt}},
		{"a kill", "mac", inRecord("f16-one", firstHalfOnLittle), []string{f16 + firstKill}},
		{"the second half of a kill", "mac", inRecord("f16-one", secondHalfOnLittle), []string{f16 + last(96)}},
	})
}

func TestEngineLittleServer(t *testing.T) {
	t.Parallel()
	safe := func(plant func(*record.Record)) func(engineResults) {
		return func(files engineResults) { plant(&files["safe"].record) }
	}
	runEngine(t, madeOnly, "little memory", []enginePlant{
		{"a finished run", "engine-mac", safe(onLittle(iFinished)), []string{msafe + `the run "finished by a new request", cut 32, ` + onIt}},
		{"a together run", "engine-mac", safe(onLittle(iFirst)), []string{msafe + `the run "together", cut 0, ` + onIt}},
		{"a kill", "engine-mac", safe(firstHalfOnLittle), []string{msafe + firstKill}},
	})
}

func TestVLLMLittleServer(t *testing.T) {
	t.Parallel()
	in := func(plant func(*record.Record)) func(*result) {
		return func(r *result) { plant(&r.record) }
	}
	spoiled(t, false, "little memory", []vllmCase{
		{"the finished run of the first cut", in(onLittle(iFinished)), `the run "finished by a new request", cut 32, ` + onIt},
		{"of the last cut", in(onLittle(iFinished + 2)), `the run "finished by a new request", cut 96, ` + onIt},
		{"a together run", in(onLittle(iFirst)), `the run "together", cut 0, ` + onIt},
		{"a kill", in(firstHalfOnLittle), firstKill},
		{"the second half of a kill", in(secondHalfOnLittle), "the kill of question 48, cut 96, " + onIt},
	})
}

// Runs without a server are not on the one with little memory.
func TestLittleServerThatNeverWas(t *testing.T) {
	var p problems
	low := record.Run{Situation: record.LowMemory}
	r := record.Record{Runs: []record.Run{{Situation: record.Alone}, low}, Kills: []record.Kill{{Question: 1}}}
	if mark := lowServer("f", r, &p); mark != "" || len(p) != 0 {
		t.Errorf("%q, %v", mark, p)
	}
}
