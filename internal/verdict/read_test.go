package verdict

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

func TestReadAndAsk(t *testing.T) {
	want := example(t)
	if want.SHA256 != sha || want.Tolerance != 0.000005 || len(want.Questions) != 2 || len(want.Values) != 4*19 {
		t.Fatalf("%+v", want)
	}
	if first := (report.Values{Question: 1, Part: "embed", Layer: -1, Every: 1, Largest: 0.5, Numbers: []float32{0.5, -0.25}}); !reflect.DeepEqual(want.Values[0], first) {
		t.Errorf("first line: %+v", want.Values[0])
	}
	ask := report.Ask{Length: 3, Questions: [][]int{{5}, {1, 2, 3}},
		Watch: []report.Place{{Question: 1}, {Question: 1, Position: 2}, {Question: 2, Position: 2}, {Question: 2, Position: 4}}}
	if got := Ask(want); !reflect.DeepEqual(got, ask) {
		t.Errorf("ask: %+v", got)
	}
}

type broken struct{ name, old, new, want string }

// refused changes one place of a good file and wants Read to say what is wrong.
func refused(t *testing.T, inTokens bool, cases []broken) {
	t.Helper()
	for _, c := range cases {
		tokens, values := tokensFile, valuesFile()
		text := &values
		file := "reading the reference layer values: "
		if inTokens {
			text, file = &tokens, "reading the reference tokens: "
		}
		if !strings.Contains(*text, c.old) {
			t.Fatalf("%s: the example does not hold %q", c.name, c.old)
		}
		*text = strings.Replace(*text, c.old, c.new, 1)
		got, err := Read(strings.NewReader(tokens), strings.NewReader(values))
		says(t, c.name, err, file, c.want)
		if !reflect.DeepEqual(got, Reference{}) {
			t.Errorf("%s: returned %+v with the error", c.name, got)
		}
	}
}

func TestReadRefusesTokens(t *testing.T) {
	refused(t, true, []broken{
		{"unknown key", `"made_on"`, `"extra": 1, "made_on"`, `unknown key "extra"`},
		{"missing key", `"made_on": "a machine",`, ``, `the key "made_on" is missing`},
		{"missing smallest_gap", `"smallest_gap": {"gap": 0.5, "question": 1, "step": 1},`, ``, `"smallest_gap" is missing`},
		{"doubled key", `"numbers"`, `"sha256": "` + sha + `", "numbers"`, `the key "sha256" is there twice`},
		{"other case", `"sha256"`, `"SHA256"`, `unknown key "SHA256"`},
		{"null", `"made_on": "a machine"`, `"made_on": null`, `"made_on" is null`},
		{"a second value", "]\n}\n", "]\n}\n{}\n", `line 13: invalid character`},
		{"cut short", "]\n}\n", "]\n", `unexpected end`},
		{"empty", tokensFile, ``, `line 1: unexpected end`},
		{"a line end in a text", `"made_on": "a machine"`, "\"made_on\": \"a\n machine\"", `line 6: invalid character`},
		{"doubled key in smallest_gap", `"gap": 0.5,`, `"gap": 0.5, "gap": 0.5,`, `smallest_gap: the key "gap" is there twice`},
		{"unknown key in smallest_gap", `"step": 1`, `"step": 1, "x": 1`, `smallest_gap: unknown key "x"`},
		{"text in smallest_gap", `"gap": 0.5`, `"gap": "0.5"`, `smallest_gap: gap: "0.5" is not a number`},
		{"null gap", `"gaps": [1, 2, 3]}`, `"gaps": [1, null]}`, `gaps: null is not a number`},
		{"text for a gap", `"gaps": [1, 2, 3]}`, `"gaps": ["1"]}`, `gaps: "1" is not a number`},
		{"not an object", tokensFile, `[]`, `not an object`},
		{"other numbers", `"float32"`, `"float16"`, `numbers: "float16", want float32`},
		{"short sha256", sha, sha[1:], `sha256: not 64 lower-case hex digits`},
		{"upper case sha256", sha, strings.ToUpper(sha), `sha256: not 64`},
		{"sha256 is a number", `"` + sha + `"`, `1`, `sha256: json`},
		{"no questions", `"questions": [`, `"questions": [], "question_": [`, `unknown key "question_"`},
		{"a question is a list", `{"prompt": [1, 2, 3], "answer": [4, 0, 6], "gaps": [1, 2, 3]}`, `[]`, `question 2: not an object`},
		{"unknown key in a question", `"gaps": [1, 2, 3]}`, `"gaps": [1], "x": 1}`, `question 1: unknown key "x"`},
		{"missing answer", `"answer": [4, 0, 6], `, ``, `question 2: the key "answer" is missing`},
		{"missing gaps", `, "gaps": [1, 2, 3]}`, `}`, `the key "gaps" is missing`},
		{"empty prompt", `[5]`, `[]`, `question 1: prompt: an empty list`},
		{"prompt is a number", `[5]`, `5`, `prompt: json`},
		{"token -1", `[7, 8, 9]`, `[7, -1, 9]`, `answer: a negative token -1`},
		{"smallest_gap too large", `"gap": 0.5`, `"gap": 1e999`, `gap: 1e999 is not a number that a float64 holds`},
		{"a gap too large", `"gaps": [1, 2, 3]}`, `"gaps": [1e999]}`, `gaps: 1e999 is not a number that a float64 holds`},
		{"negative token", `[7, 8, 9]`, `[7, -8, 9]`, `answer: a negative token -8`},
		{"token with a point", `[5]`, `[5.0]`, `prompt: 5.0 is not a whole number`},
		{"token too large", `[5]`, `[99999999999999999999]`, `not a whole number that fits`},
		{"null token", `[5]`, `[null]`, `null is not a whole number`},
		{"one answer token", `[7, 8, 9]`, `[7]`, `question 1: answer: fewer than 2 tokens`},
		{"answers of two lengths", `[4, 0, 6]`, `[4, 0]`, `question 2: 2 answer tokens, question 1 has 3`},
	})
	_, err := Read(strings.NewReader(strings.Replace(tokensFile, "[\n    {", `[], "x": [{`, 1)), strings.NewReader(valuesFile()))
	says(t, "unknown list", err, `unknown key "x"`)
	empty := tokensFile[:strings.Index(tokensFile, `"questions"`)] + "\"questions\": []}"
	_, err = Read(strings.NewReader(empty), strings.NewReader(valuesFile()))
	says(t, "no question", err, "questions: an empty list")
}

func TestReadRefusesValues(t *testing.T) {
	line := `{"question": 1, "position": 0, "part": "embed", "layer": -1, "every": 1, "largest": 0.5, "numbers": [0.5, -0.25]}`
	refused(t, false, []broken{
		{"unknown key", `"tolerance"`, `"x": 1, "tolerance"`, `unknown key "x"`},
		{"not an object", valuesFile(), `7`, `not an object`},
		{"missing tolerance", `"tolerance": 5e-06,`, ``, `the key "tolerance" is missing`},
		{"a second value", "]\n}\n", "]\n}\n1", `invalid character`},
		{"another model", sha, strings.Repeat("a", 64), `sha256: "aaaaaaaa`},
		{"another model, named", sha, strings.Repeat("a", 64), `but the tokens are of "0123`},
		{"tolerance 0", `5e-06`, `0`, `tolerance: 0, want more than 0`},
		{"tolerance too wide", `5e-06`, `2.1e-05`, `at most 2e-05`},
		{"tolerance negative", `5e-06`, `-5e-06`, `tolerance: -5e-06`},
		{"tolerance as text", `5e-06`, `"5e-06"`, `not a number`},
		{"no lines", `"values": [`, `"values": [], "y": [`, `unknown key "y"`},
		{"missing key in a line", `"every": 1, `, ``, `values line 1: the key "every" is missing`},
		{"a line's key twice", `"question": 1,`, `"question": 2, "question": 1,`, `values line 1: the key "question" is there twice`},
		{"a line's key in another case", `"question": 1,`, `"question": 1, "QUESTION": 2,`, `unknown key "QUESTION"`},
		{"null largest", `"largest": 0.5`, `"largest": null`, `"largest" is null`},
		{"null number", `[0.5, -0.25]`, `[0.5, null]`, `numbers: null is not a number`},
		{"too small for float32", `[0.5, -0.25]`, `[0.5, 1e-50]`, `1e-50 is not a number that a float32 holds`},
		{"too small, upper case", `[0.5, -0.25]`, `[0.5, 1E-50]`, `1E-50 is not a number`},
		{"too large for float32", `[0.5, -0.25]`, `[0.5, 1e39]`, `1e39 is not a number that a float32 holds`},
		{"not a number", `[0.5, -0.25]`, `[0.5, NaN]`, `invalid character`},
		{"no numbers", `[0.5, -0.25]`, `[]`, `numbers: an empty list`},
		{"text for a number", `"position": 0`, `"position": "0"`, `position: "0" is not a whole number`},
		{"text for layer", `"layer": -1`, `"layer": -1.0`, `layer: -1.0 is not`},
		{"text for every", `"every": 1`, `"every": 1e0`, `every: 1e0 is not`},
		{"number for part", `"embed"`, `1`, `part: json`},
		{"tolerance too large for float64", `5e-06`, `1e999`, `tolerance: 1e999 is not a number that a float64 holds`},
		{"largest too large for float32", `"largest": 0.5`, `"largest": 1e39`, `largest: 1e39 is not a number that a float32 holds`},
		{"every 0", `"every": 1`, `"every": 0`, `every is 0`},
		{"largest 0", `"largest": 0.5, "numbers": [0.5, -0.25]`, `"largest": 0, "numbers": [0, 0]`, `largest is 0`},
		{"largest too small", `"largest": 0.5`, `"largest": 0.25`, `largest is 0.25, the largest number kept is 0.5`},
		{"largest too large with all kept", `"largest": 0.5`, `"largest": 0.75`, `largest is 0.75`},
		{"a line missing", line + ",\n", ``, `75 lines, not two places of 11`},
		{"a line twice", line + ",\n", line + ",\n" + line + ",\n", `77 lines, not two places of 19`},
		{"the last line missing", `,
    {"question": 2, "position": 4, "part": "scores", "layer": -1, "every": 1, "largest": 0.5, "numbers": [` + scoresOf(6) + `]}`, ``, `75 lines, not two places of 19`},
		{"a part out of order", `"query", "layer": 0`, `"key", "layer": 0`, `values line 3 is question 1, position 0, layer 0, key, want question 1, position 0, layer 0, query`},
		{"a wrong layer", `"key", "layer": 0`, `"key", "layer": 1`, `values line 4 is`},
		{"not the end of the question", `"position": 0`, `"position": 1`, `values line 1 is question 1, position 1, layer -1, embed, want question 1, position 0`},
		{"question 0", `"question": 1`, `"question": 0`, `values line 1: question 0 does not follow question 0 among 2`},
		{"fewer numbers than in the first place", `"position": 2, "part": "embed", "layer": -1, "every": 1, "largest": 0.5, "numbers": [0.5, -0.25]`,
			`"position": 2, "part": "embed", "layer": -1, "every": 1, "largest": 0.5, "numbers": [0.5]`, `values line 20 keeps 1 numbers, every 1, the same row of the first place 2, every 1`},
		{"another every", `"position": 2, "part": "embed", "layer": -1, "every": 1`, `"position": 2, "part": "embed", "layer": -1, "every": 2`, `every 2, the same row`},
	})
}

// Whole places that are there twice, or for a question the tokens do not have.
func TestReadRefusesQuestions(t *testing.T) {
	want := example(t)
	places := func(questions ...int) error {
		spoiled := want
		spoiled.Values = nil
		for _, q := range questions {
			for _, v := range want.Values[(q%10-1)*38 : q%10*38] {
				v.Question += q / 10
				spoiled.Values = append(spoiled.Values, v)
			}
		}
		return complete(spoiled)
	}
	if err := places(2); err != nil {
		t.Errorf("one question of two, as for the real model: %v", err)
	}
	says(t, "one place of the second question", complete(Reference{Questions: want.Questions, Values: want.Values[:57]}), "57 lines, not two places of 19")
	says(t, "twice", places(1, 1), "question 1 does not follow question 1 among 2")
	says(t, "backwards", places(2, 1), "question 1 does not follow question 2")
	says(t, "too high", places(12), "question 3 does not follow question 0 among 2")
	says(t, "no last normalize", complete(Reference{Values: want.Values[:17]}), "do not begin with a place")
	says(t, "no layer", complete(Reference{Values: []report.Values{want.Values[0], want.Values[17], want.Values[18]}}), "do not begin")
	mixed := want
	mixed.Values = append(append([]report.Values{}, want.Values[:19]...), want.Values[57:]...)
	says(t, "second place of another question", complete(mixed), "values line 20 is question 2, position 4", "want question 1, position 2")
}

// A reference of one question, as a smaller one might be.
func TestAskOfOneQuestion(t *testing.T) {
	want := example(t)
	want.Questions = want.Questions[:1]
	if ask := Ask(want); ask.Length != 3 {
		t.Errorf("length %d", ask.Length)
	}
}

func TestFailingReader(t *testing.T) {
	broken := iotest.ErrReader(io.ErrClosedPipe)
	_, err := Read(broken, strings.NewReader(valuesFile()))
	says(t, "tokens", err, "reading the reference tokens", "closed pipe")
	_, err = Read(strings.NewReader(tokensFile), broken)
	says(t, "values", err, "reading the reference layer values", "closed pipe")
}
