package gate

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/record"
)

func join(p problems) error {
	if len(p) == 0 {
		return nil
	}
	return errorList(p)
}

type errorList []error

func (l errorList) Error() string   { return "problems" }
func (l errorList) Unwrap() []error { return l }

func together(s *set) error {
	var p problems
	same(s.results(), &p)
	return join(p)
}

func not(file, other, what string) string {
	return "mac/" + file + ".json: not one experiment with mac/" + other + ".json: they differ in " + what
}

func TestSame(t *testing.T) {
	q8 := func(file, what string) string { return not(file, "q8_0-normal", what) }
	f16Others := func(what string) []string {
		return []string{not("f16-one", "f16-normal", what), not("f16-speed", "f16-normal", what)}
	}
	run(t, together, []planted{
		{"honest", "mac", func(*set) {}, nil},
		{"system", "mac", inRecord("f16-normal", func(r *record.Record) { r.System = "linux amd64" }),
			slices.Concat([]string{q8("f16-normal", "the system")}, f16Others("the system"))},
		{"build", "mac", servers("q8_0-one", func(s *record.Server) { s.Build = "build 13647 (other)" }),
			[]string{q8("q8_0-one", "the build line")}},
		{"a second build in one file", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Servers[3].Build = "a" }),
			[]string{q8("q8_0-one", "the build line")}},
		{"one library", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Files[1].SHA256 = "0000" }),
			[]string{q8("q8_0-one", "the server file libllama.dylib")}},
		{"one library of the other format", "mac", heads("f16", func(h *record.Head) { h.Files[1].SHA256 = "0000" }),
			[]string{q8("f16-normal", "the server file libllama.dylib")}},
		{"a library more", "mac", inRecord("q8_0-one", func(r *record.Record) {
			r.Files = append(r.Files, record.File{Name: "libextra.dylib"})
		}), []string{q8("q8_0-one", "the server file libextra.dylib")}},
		{"the same files another way", "mac", inRecord("q8_0-one", func(r *record.Record) {
			r.Files[0], r.Files[1] = r.Files[1], r.Files[0]
		}), []string{q8("q8_0-one", "the server file list, which has the same entries another way")}},
		{"model", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Files[3].SHA256 = "0000" }),
			[]string{q8("q8_0-one", "the model file")}},
		{"command", "mac", inRecord("q8_0-one", func(r *record.Record) { dropKVU(&r.Head) }),
			[]string{q8("q8_0-one", "the command")}},
		{"questions sum", "mac", inRecord("q8_0-one", func(r *record.Record) { r.QuestionsSHA256 = "00" }),
			[]string{q8("q8_0-one", "the questions")}},
		{"questions", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Questions = 47 }),
			[]string{q8("q8_0-one", "the questions")}},
		{"length", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Length = 127 }),
			[]string{q8("q8_0-one", "the questions")}},
		{"processor", "mac", inRecord("q8_0-one", func(r *record.Record) { r.Processor = "Other" }),
			[]string{q8("q8_0-one", "the processor")}},
		{"info", "mac", servers("q8_0-one", func(s *record.Server) { s.Info = "y" }),
			[]string{q8("q8_0-one", "the system info line")}},
		{"CPU library", "mac", servers("q8_0-one", func(s *record.Server) { s.Backend = "y" }),
			[]string{q8("q8_0-one", "the CPU library")}},
		// The jobs of the two formats can get two processors.
		{"the other format on another processor", "mac", func(s *set) {
			heads("f16", func(h *record.Head) { h.Processor = "Other" })(s)
			servers("f16", func(s *record.Server) { s.Info, s.Backend = "y", "z" })(s)
		}, nil},
		{"the order of the servers", "mac", func(s *set) {
			for _, name := range []string{"q8_0-normal", "q8_0-one"} {
				r := s.records[name]
				r.Servers[0].Info = "a"
				if name == "q8_0-one" {
					r.Servers[0].Info, r.Servers[1].Info = r.Servers[1].Info, "a"
				}
			}
			s.speeds["q8_0-speed"].Servers[1].Info = "a"
		}, nil},
	})
}

// refused and prd are the judge's rows and the PRD's numbers on their own.
func refused(s *set) error {
	var p problems
	for _, r := range s.results() {
		counts(r, &p)
	}
	return join(p)
}

func prd(s *set) error {
	var p problems
	numbers(s.results(), &p)
	return join(p)
}

func TestJudged(t *testing.T) {
	nobody := func(r *record.Record) { r.Runs[iLow].After.Pushed = r.Runs[iLow].Before.Pushed }
	run(t, refused, []planted{
		{"a row", "mac", inRecord("f16-one", nobody),
			[]string{f16 + `the row "too little memory" (cut 0, run 0) is refused (not-pushed-out): `}},
		{"the speed", "mac", inSpeed("f16-speed", func(s *record.Speed) { s.Rounds[1].Run.Seconds = 9 }),
			[]string{fsp + "the speed result is refused (too-noisy): "}},
	})
	zero := func(run int, said string) planted {
		return planted{"one token per step, " + said, "mac", inRecord("f16-one", func(r *record.Record) { change(r, run) }),
			[]string{f16 + `with one token per step everything must give 0, the row ` + said + " has 1 changed"}}
	}
	run(t, prd, []planted{
		{"honest", "mac", func(*set) {}, nil},
		zero(iFirst, `"sent together, calculated apart" (cut 0, run 1)`),
		zero(iLow, `"too little memory" (cut 0, run 0)`),
		{"together gives 0 once", "mac", inRecord("q8_0-normal", func(r *record.Record) { r.Runs[iSecond].Answers[6].Tokens = tokens(7) }),
			[]string{q8 + "together must give more than 0 changed for the 8-bit file, run 2 gives 0"}},
		{"refused rows are not counted", "mac", inRecord("q8_0-normal", func(r *record.Record) { r.Runs = r.Runs[:iSecond] }), nil},
	})
}

// What a speed file and a results file must share before a price goes under the
// table of the one.
func TestTableAndSpeed(t *testing.T) {
	s := honest("mac")
	results := s.results()
	table, price := results[1], results[2]
	if got := Differs(table.head, price.head); got != "" {
		t.Errorf("honest files differ in %s", got)
	}
	if _, err := makeTable(table, price); err != nil {
		t.Error(err)
	}
	price.head.Processor = "Other"
	_, err := makeTable(table, price)
	problemsAre(t, err, []string{"mac/q8_0-speed.json and the results file differ in the processor: its price does not belong under this table"})
}
