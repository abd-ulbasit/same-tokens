package main

// The layer values of the watched positions of one question, collected while the
// engine calculates them.

import (
	"fmt"
	"maps"
	"slices"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

type watchedValues struct {
	question int
	// The lines of each watched position, in the order the engine made them. A
	// step of several rows gives the parts of all of them in turn, so each
	// position collects its own.
	watched map[int][]report.Values
}

// newWatchedValues watches the places of this question, counted from 1.
func newWatchedValues(question int, places []report.Place) *watchedValues {
	v := &watchedValues{question: question, watched: map[int][]report.Values{}}
	for _, p := range places {
		if p.Question == question {
			v.watched[p.Position] = nil
		}
	}
	return v
}

// watch is schedule.Request.Watch: nil for a position nobody asked about.
func (v *watchedValues) watch(position int) func(part string, layer int, numbers []float32) {
	if _, ok := v.watched[position]; !ok {
		return nil
	}
	return func(part string, layer int, numbers []float32) {
		var largest float32
		for _, x := range numbers {
			largest = max(largest, x, -x)
		}
		v.keep(report.Values{
			Question: v.question, Position: position, Part: part, Layer: layer, Every: 1, Largest: largest,
			Numbers: slices.Clone(numbers), // numbers is only ours during this call
		})
	}
}

// keep puts a line in its position's list. A position that is read again after a
// push-out replaces its lines one by one and drops none: the second reading may
// have no scores, because its token is no longer the last one known, and those
// of the first reading must stay.
func (v *watchedValues) keep(line report.Values) {
	lines := v.watched[line.Position]
	at := slices.IndexFunc(lines, func(old report.Values) bool {
		return old.Part == line.Part && old.Layer == line.Layer
	})
	if at < 0 {
		v.watched[line.Position] = append(lines, line)
		return
	}
	lines[at] = line
}

// missing names a watched position that lacks lines: one of every part in every
// layer, and the three outside the layers. The ask file is refused when it could
// not get them all, so this says that the line has changed, and the run must not
// go on as if nobody had asked.
func (v *watchedValues) missing(layers int) error {
	want := (len(report.Parts)-3)*layers + 3
	for _, position := range slices.Sorted(maps.Keys(v.watched)) {
		if n := len(v.watched[position]); n != want {
			return fmt.Errorf("question %d, position %d: %d lines of layer values, want %d",
				v.question, position, n, want)
		}
	}
	return nil
}

// all puts the watched positions one after the other, lowest first.
func (v *watchedValues) all() []report.Values {
	var all []report.Values
	for _, position := range slices.Sorted(maps.Keys(v.watched)) {
		all = append(all, v.watched[position]...)
	}
	return all
}
