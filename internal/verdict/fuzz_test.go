package verdict

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Whatever Read accepts, a plain reader understands in the same way, and it can
// be asked about.
func FuzzRead(f *testing.F) {
	tokens, values := tokensFile, valuesFile()
	f.Add(tokens, values)
	for _, c := range [][2]string{
		{`"question": 1`, `"question": 1, "question": 2`},
		{`"question": 1`, `"question": 1, "QUESTION": 2`},
		{`"largest": 0.5`, `"largest": null`},
		{`"tolerance": 5e-06,`, ``},
		{`-0.25`, `1e-50`},
		{`-0.25`, `1e39`},
		{"]\n}\n", "]\n}\n{}"},
	} {
		f.Add(tokens, strings.Replace(values, c[0], c[1], 1))
		f.Add(strings.Replace(tokens, c[0], c[1], 1), values)
	}
	f.Fuzz(func(t *testing.T, tokens, values string) {
		want, err := Read(strings.NewReader(tokens), strings.NewReader(values))
		if err != nil {
			return
		}
		Ask(want)
		var plain struct {
			SHA256    string
			Tolerance float64
			Values    []report.Values
		}
		if err := json.Unmarshal([]byte(values), &plain); err != nil {
			t.Fatal(err)
		}
		if plain.SHA256 != want.SHA256 || plain.Tolerance != want.Tolerance || !reflect.DeepEqual(plain.Values, want.Values) {
			t.Errorf("read %+v, a plain reader reads %+v", want.Values, plain.Values)
		}
	})
}
