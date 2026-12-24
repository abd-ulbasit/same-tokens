package report

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// seeds are a good file, an empty one, and small changes of them that a plain
// JSON reader would take without a word.
func seeds(f *testing.F, full, empty []byte, key string) {
	f.Add(full)
	f.Add(empty)
	for _, c := range [][2]string{
		{"}\n", "}\n "},
		{"}\n", "}\n{}"},
		{key, strings.ToUpper(key)},
		{key, key + `:1,` + key},
		{"[]", "null"},
		{"[]", "[null]"},
		{":0", ":-0"},
		{":0", ":1e999"},
	} {
		f.Add([]byte(strings.Replace(string(empty), c[0], c[1], 1)))
		f.Add([]byte(strings.Replace(string(full), c[0], c[1], 1)))
	}
}

// Whatever ReadRun accepts is written back byte for byte and reads the same.
func FuzzReadRun(f *testing.F) {
	full := fullRun()
	full.Values[0].Numbers = hard
	seeds(f, writtenRun(f, full), writtenRun(f, Run{SHA256: sha}), `"threads"`)
	seeds(f, writtenRun(f, togetherRun()), writtenRun(f, Run{SHA256: sha, Steps: [][][3]int{{}}}), `"steps"`)
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := ReadRun(bytes.NewReader(data))
		if err != nil {
			return
		}
		again := writtenRun(t, r)
		got, err := ReadRun(bytes.NewReader(again))
		if !bytes.Equal(again, data) || err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("accepted %q, writes %q, reads %+v, %v", data, again, got, err)
		}
	})
}

func FuzzReadAsk(f *testing.F) {
	seeds(f, writtenAsk(f, fullAsk()), writtenAsk(f, Ask{}), `"length"`)
	seeds(f, writtenAsk(f, togetherAsk()), writtenAsk(f, Ask{Arrives: []int{0}}), `"arrives"`)
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := ReadAsk(bytes.NewReader(data))
		if err != nil {
			return
		}
		again := writtenAsk(t, a)
		got, err := ReadAsk(bytes.NewReader(again))
		if !bytes.Equal(again, data) || err != nil || !reflect.DeepEqual(got, a) {
			t.Errorf("accepted %q, writes %q, reads %+v, %v", data, again, got, err)
		}
	})
}
