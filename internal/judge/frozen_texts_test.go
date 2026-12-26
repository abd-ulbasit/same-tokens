package judge_test

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/judge"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const (
	frozenCount = 2000
	frozenSeed  = 1223 // part of the frozen texts: another seed gives other texts
)

// anyCode is for a text where the maker does not say what must come out.
const anyCode judge.Code = "(any)"

type frozenText struct {
	name      string
	speed     bool
	want      judge.Code // a code one row must have; Counts: no row is refused
	newFields bool       // holds a field of milestone 5
	text      []byte
}

// draw makes the text number n. It depends on n alone, so a case that is added at
// the end of a list does not move the random numbers of another text.
type draw struct {
	rng *rand.Rand
	shape
}

func newDraw(n int) *draw {
	d := &draw{rng: rand.New(rand.NewPCG(frozenSeed, uint64(n)))}
	d.shape = randomShape(d.rng)
	return d
}

// frozenTexts gives the same texts on every run: first every case of a rule, then
// the fields of milestone 5, then texts that no reader takes, and then the cases
// again with other numbers, alone and two at a time.
func frozenTexts(t *testing.T) []frozenText {
	t.Helper()
	m := &maker{t: t}
	table, speed := tableCases(), speedCases()
	for _, c := range table {
		m.table(c.name, c.want, c)
	}
	for _, c := range speed {
		m.speed(c.name, c.want, c)
	}
	m.newFields(table, speed)
	m.asTheEngine()
	m.unreadable()
	for n := 0; len(m.texts) < frozenCount; n++ {
		d := newDraw(len(m.texts))
		switch {
		case n%8 == 0:
			c := speed[d.rng.IntN(len(speed))]
			m.speed("again: "+c.name, c.want, c)
		case n%8 == 1:
			m.speed("two of the price", anyCode, two(d.rng, speed)...)
		case n%2 == 0:
			c := table[d.rng.IntN(len(table))]
			m.table("again: "+c.name, c.want, c)
		default:
			m.table("two at once", anyCode, two(d.rng, table)...)
		}
	}
	return m.texts
}

// two picks two cases, at most one of which takes something out of a list, and
// that one last, so that the other finds its place.
func two[C interface{ takesOut() bool }](rng *rand.Rand, all []C) []C {
	for {
		a, b := all[rng.IntN(len(all))], all[rng.IntN(len(all))]
		if !a.takesOut() {
			return []C{a, b}
		}
		if !b.takesOut() {
			return []C{b, a}
		}
	}
}

type maker struct {
	t     *testing.T
	texts []frozenText
}

func (m *maker) add(c frozenText) {
	if len(m.texts) >= frozenCount {
		m.t.Fatalf("more than %d texts: the frozen file holds that many", frozenCount)
	}
	m.texts = append(m.texts, c)
}

func (m *maker) table(name string, want judge.Code, cases ...tableCase) {
	d := newDraw(len(m.texts))
	for _, c := range cases {
		if c.shape != nil {
			c.shape(&d.shape)
		}
	}
	r := d.honest()
	for _, c := range cases {
		c.spoil(d, &r)
	}
	m.add(frozenText{name: name, want: want, text: m.written(r)})
}

func (m *maker) speed(name string, want judge.Code, cases ...speedCase) {
	d := newDraw(len(m.texts))
	s := d.honestSpeed()
	for _, c := range cases {
		c.spoil(d, &s)
	}
	m.add(frozenText{name: name, speed: true, want: want, text: m.writtenSpeed(s)})
}

func (m *maker) written(r record.Record) []byte {
	var out bytes.Buffer
	if err := record.Write(&out, r); err != nil {
		m.t.Fatalf("text %d: %v", len(m.texts), err)
	}
	return out.Bytes()
}

func (m *maker) writtenSpeed(s record.Speed) []byte {
	var out bytes.Buffer
	if err := record.WriteSpeed(&out, s); err != nil {
		m.t.Fatalf("text %d: %v", len(m.texts), err)
	}
	return out.Bytes()
}

// unreadable are honest files changed by hand in ways that no reader may take.
func (m *maker) unreadable() {
	changes := []struct{ name, old, new string }{
		{"an unknown key", `"Format":1,`, `"Format":1,"More":1,`},
		{"a key in another case", `"Processor":`, `"processor":`},
		{"a key twice", `"Format":1,`, `"Format":1,"Format":1,`},
		{"a key left out", `"Load":0,`, ``},
		{"another format", `"Format":1,`, `"Format":2,`},
		{"a negative count", `"Lost":`, `"Lost":-`},
		// Nothing else refuses these two, so only the reader stands in their way.
		{"a negative memory", `"Memory":4096`, `"Memory":-4096`},
		{"a negative load", `"Load":0,`, `"Load":-1,`},
		{"a space", `"Format":1,`, `"Format": 1,`},
		{"a home path", `"Processor":"a processor"`, `"Processor":"/ho` + `me/somebody/x"`},
		{"something behind the end", "}\n", "}\n{}\n"},
		{"an empty new field", `"Streams":1`, `"Streams":1,"Broken":""`},
		{"an empty list of the unsaid", `"Questions":`, `"Unsaid":[],"Questions":`},
		{"an empty name of the server", `"Questions":`, `"Speaks":"","Questions":`},
	}
	for _, c := range changes {
		for _, speed := range []bool{false, true} {
			d := newDraw(len(m.texts))
			var text []byte
			if speed {
				text = m.writtenSpeed(d.honestSpeed())
			} else {
				text = m.written(d.honest())
			}
			times := 1
			// In every place: rounds whose servers differ would be refused anyway.
			if strings.HasPrefix(c.name, "a negative m") || c.name == "a negative load" {
				times = -1
			}
			changed := strings.Replace(string(text), c.old, c.new, times)
			if changed == string(text) {
				m.t.Fatalf("%s: %q is not in the text", c.name, c.old)
			}
			m.add(frozenText{name: c.name, speed: speed, want: anyCode, text: []byte(changed)})
		}
	}
}
