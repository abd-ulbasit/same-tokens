package weights

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

// file puts a safetensors file together: the header's length, the header, the numbers.
func file(header string, data ...byte) []byte {
	out := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	return append(append(out, header...), data...)
}

// oneTensor is one good entry of a header.
func oneTensor(name, shape, offsets string) string {
	return `"` + name + `":{"dtype":"BF16","shape":` + shape + `,"data_offsets":` + offsets + `}`
}

func TestKnownNumbers(t *testing.T) {
	// 1, -2, 0.5, +infinity, the smallest number above 0, and -0, as bfloat16.
	data := []byte{0x01, 0x00, 0x00, 0x80, 0x80, 0x3f, 0x00, 0xc0, 0x00, 0x3f, 0x80, 0x7f}
	// "b" comes first in the file, "a" first by name: only the offsets give the order.
	header := `{"__metadata__":{"format":"pt"},` + oneTensor("b", "[2]", "[0,4]") + "," + oneTensor("a", "[2,2]", "[4,12]") + "}   "
	got, err := Parse(file(header, data...))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]uint32{
		"a": {0x3f800000, 0xc0000000, 0x3f000000, 0x7f800000},
		"b": {0x00010000, 0x80000000},
	}
	shapes := map[string][]int{"a": {2, 2}, "b": {2}}
	if len(got) != len(want) {
		t.Fatalf("got %d tensors, want %d", len(got), len(want))
	}
	for name, bits := range want {
		var have []uint32
		for _, v := range got[name].Values {
			have = append(have, math.Float32bits(v))
		}
		if !reflect.DeepEqual(have, bits) || !reflect.DeepEqual(got[name].Shape, shapes[name]) {
			t.Errorf("%s: bits %#x of shape %v, want %#x of shape %v", name, have, got[name].Shape, bits, shapes[name])
		}
	}
}

// bad is every file that must be refused. says is part of the error: without it a
// case could be refused by another check than its own, and that check could go.
var bad = func() []badFile {
	one := oneTensor("a", "[1]", "[0,2]")
	two := []byte{0, 0}
	with := func(name, says, entry string, data ...byte) badFile {
		return badFile{name, says, file("{"+entry+"}", data...)}
	}
	a := func(name, says, shape, offsets string, size int) badFile {
		return with(name, says, oneTensor("a", shape, offsets), make([]byte, size)...)
	}
	raw := func(name, says, inner string) badFile { return with(name, says, `"a":`+inner, two...) }
	length := func(name string, n uint64) badFile {
		return badFile{name, "header length", append(binary.LittleEndian.AppendUint64(nil, n), "{}"...)}
	}
	return []badFile{
		{"empty file", "too short", nil},
		{"cut in the length", "too short", []byte{2, 0, 0}},
		{"one byte short of the length", "too short", make([]byte, 7)},
		length("length past the end", 3),
		length("length near 2^63", 1<<63-1),
		length("length 2^63", 1<<63),
		length("length near 2^64", 1<<64-4),
		{"cut-off header", "header length", file("{"+one+"}", two...)[:20]},
		{"cut-off numbers", "past the end", file("{"+one+"}", 0)},
		{"cut-off JSON", "ends too soon", file(`{"a":{"dtype":"BF16"`)},
		{"no header", "ends too soon", file("")},
		{"header is a list", "want {", file("[]")},
		{"space before the header", "begins with", file(" {}")},
		{"newline before the header", "begins with", file("\n{}")},
		with("half a surrogate in a name", "U+FFFD", oneTensor(`\ud800`, "[1]", "[0,2]"), two...),
		{"half a surrogate in the metadata", "U+FFFD", file(`{"__metadata__":{"a":"\udc00"}}`)},
		{"not UTF-8", "UTF-8", file("{\"\xff\":1}")},
		{"text after the header", "after", file("{} x")},
		{"newline after the header", "after", file("{}\n")},
		{"second object", "after", file("{}{}")},
		{"zero byte after the header", "after", file("{}\x00")},
		with("same tensor twice", "twice", one+","+one, two...),
		with("same tensor twice, one escaped", "twice", one+","+oneTensor(`\u0061`, "[1]", "[0,2]"), two...),
		raw("same key twice", "twice", `{"dtype":"BF16","dtype":"BF16","shape":[1],"data_offsets":[0,2]}`),
		raw("unknown key", "unknown key", `{"dtype":"BF16","shape":[1],"data_offsets":[0,2],"x":1}`),
		raw("DTYPE", "unknown key", `{"DTYPE":"BF16","shape":[1],"data_offsets":[0,2]}`),
		raw("Shape", "unknown key", `{"dtype":"BF16","Shape":[1],"data_offsets":[0,2]}`),
		raw("no dtype", "missing", `{"shape":[1],"data_offsets":[0,2]}`),
		raw("no shape", "missing", `{"dtype":"BF16","data_offsets":[0,2]}`),
		raw("no offsets", "missing", `{"dtype":"BF16","shape":[1]}`),
		raw("tensor null", "want {", `null`),
		a("shape null", "want [", "null", "[0,2]", 2),
		a("offsets null", "want [", "[1]", "null", 2),
		a("number 1.0", "whole number", "[1.0]", "[0,2]", 2),
		a("number 1e3", "whole number", "[1e3]", "[0,2000]", 2000),
		a("number as text", "whole number", `["1"]`, "[0,2]", 2),
		a("negative number", "whole number", "[-1]", "[0,2]", 2),
		a("minus zero", "whole number", "[1]", "[-0,2]", 2),
		a("list in the shape", "got a list", "[[1]]", "[0,2]", 2),
		a("nine sizes", "more than 8", "[1,1,1,1,1,1,1,1,1]", "[0,2]", 2),
		a("shape empty", "empty", "[]", "[0,2]", 2),
		a("shape holds 0", "holds 0", "[0]", "[0,0]", 0),
		a("product overflows to 1", "more numbers", "[3,6148914691236517207]", "[0,10]", 10),
		a("product overflows to 0", "more numbers", "[4294967296,4294967296]", "[0,2]", 2),
		a("number too large", "whole number", "[99999999999999999999]", "[0,2]", 2),
		a("sizes that would turn negative", "whole number", "[18446744073709551615,18446744073709551615]", "[0,2]", 2),
		a("huge shape", "more numbers", "[1099511627776]", "[0,2]", 2),
		a("huge shape and offsets", "past the end", "[1099511627776]", "[0,2199023255552]", 2),
		a("one offset", "2 offsets", "[1]", "[0]", 2),
		a("three offsets", "2 offsets", "[1]", "[0,2,2]", 2),
		a("begin after end", "after its end", "[1]", "[2,0]", 2),
		a("past the end", "is the file cut off?", "[2]", "[0,4]", 2),
		a("begin odd", "odd", "[1]", "[1,3]", 4),
		a("end odd", "odd", "[1]", "[0,3]", 4),
		a("shape too small for the size", "shape", "[1]", "[0,4]", 4),
		a("shape too large for the size", "shape", "[2]", "[0,2]", 4),
		with("overlap", "overlap", oneTensor("a", "[2]", "[0,4]")+","+oneTensor("b", "[2]", "[2,6]"), make([]byte, 6)...),
		with("same bytes twice", "overlap", one+","+oneTensor("b", "[1]", "[0,2]"), two...),
		with("hole between two", "hole", one+","+oneTensor("b", "[1]", "[4,6]"), make([]byte, 6)...),
		a("hole at the start", "hole", "[1]", "[2,4]", 4),
		a("bytes after the last", "after the last", "[1]", "[0,2]", 4),
		{"bytes and no tensor", "after the last", file("{}", two...)},
		raw("other number type", "BF16", `{"dtype":"F32","shape":[1],"data_offsets":[0,2]}`),
		raw("number type not text", "BF16", `{"dtype":1,"shape":[1],"data_offsets":[0,2]}`),
		{"metadata null", "want {", file(`{"__metadata__":null}`)},
		{"metadata is text", "want {", file(`{"__metadata__":"pt"}`)},
		{"metadata holds a number", "text", file(`{"__metadata__":{"format":1}}`)},
		{"metadata holds an object", "text", file(`{"__metadata__":{"format":{}}}`)},
		{"metadata twice", "twice", file(`{"__metadata__":{},"__metadata__":{}}`)},
		{"metadata key twice", "twice", file(`{"__metadata__":{"a":"1","a":"1"}}`)},
	}
}()

type badFile struct {
	name, says string
	file       []byte
}

func TestRefused(t *testing.T) {
	for _, c := range bad {
		got, err := Parse(c.file)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %d tensors, error %v; want an error that says %q", c.name, len(got), err, c.says)
		}
	}
}

func TestErrorNamesTheTensor(t *testing.T) {
	_, err := Parse(file("{"+oneTensor("model.norm.weight", "[3]", "[0,2]")+"}", 0, 0))
	for _, part := range []string{"model.norm.weight", "[3]", "2 bytes"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("error %v does not say %q", err, part)
		}
	}
}

// Text from the header is cut in an error: else one long name makes a longer error.
func TestErrorsAreShort(t *testing.T) {
	long := strings.Repeat("é", 10_000)
	digits := strings.Repeat("1", 10_000)
	good := oneTensor(long, "[1]", "[0,2]")
	in := func(entries string) []byte { return file("{"+entries+"}", 0, 0, 0, 0) }
	for what, c := range map[string][]byte{
		"tensor name":      in(oneTensor(long, "[0]", "[0,2]")),
		"name twice":       in(good + "," + good),
		"overlap":          in(oneTensor("a", "[2]", "[0,4]") + "," + oneTensor(long, "[1]", "[2,4]")),
		"hole":             in(oneTensor(long, "[1]", "[2,4]")),
		"unknown key":      in(`"a":{"` + long + `":1}`),
		"metadata key":     in(`"__metadata__":{"` + long + `":1}`),
		"number type":      in(`"a":{"dtype":"` + long + `"}`),
		"text in a shape":  in(`"a":{"shape":["` + long + `"]}`),
		"long number":      in(`"a":{"shape":[` + digits + `]}`),
		"text for a shape": in(`"a":{"shape":"` + long + `"}`),
	} {
		_, err := Parse(c)
		if err == nil || len(err.Error()) > 300 || !utf8.ValidString(err.Error()) {
			t.Errorf("%s: error of %d bytes: %.300v", what, len(fmt.Sprint(err)), err)
		}
	}
}

func TestShortKeeps40Characters(t *testing.T) {
	for in, want := range map[string]string{
		strings.Repeat("é", 40): strings.Repeat("é", 40),
		strings.Repeat("é", 41): strings.Repeat("é", 40) + "...",
	} {
		if got := short(in); got != want {
			t.Errorf("short(%q) = %q, want %q", in, got, want)
		}
	}
}

// A short file must not make Parse ask for much memory, whatever its header claims.
func TestShortHostileFileAllocatesLittle(t *testing.T) {
	var before, after runtime.MemStats
	for _, c := range bad {
		runtime.ReadMemStats(&before)
		_, err := Parse(c.file)
		runtime.ReadMemStats(&after)
		if asked := after.TotalAlloc - before.TotalAlloc; err == nil || asked > 64<<10 {
			t.Errorf("%s: a file of %d bytes, error %v, asked for %d bytes", c.name, len(c.file), err, asked)
		}
	}
}

// A long list must be refused where it gets too long, not after it is kept.
func TestLongShapeAllocatesLittle(t *testing.T) {
	header := "{" + oneTensor("a", "["+strings.Repeat("1,", 100_000)+"1]", "[0,2]") + "}"
	in := file(header, 0, 0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := Parse(in)
	runtime.ReadMemStats(&after)
	if asked := after.TotalAlloc - before.TotalAlloc; err == nil || asked > uint64(4*len(in)) {
		t.Errorf("a file of %d bytes, error %v, asked for %d bytes", len(in), err, asked)
	}
}

// testdata holds the header of SmolLM2-135M's model.safetensors, without the
// numbers: https://huggingface.co/HuggingFaceTB/SmolLM2-135M, Apache 2.0, at
// commit 93efa2f097d58c2a74874c7e644dbc9b0cee75a2, as in reference/reference.py.
func TestRealHeader(t *testing.T) {
	header, err := os.ReadFile("testdata/smollm2-135m.header")
	if err != nil {
		t.Fatal(err)
	}
	const size = 269_030_016 // bytes after the header in the real file
	got, err := readHeader(header, size)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) != 30_528 || len(got) != 272 {
		t.Errorf("%d tensors in %d bytes, want 272 in 30528", len(got), len(header))
	}
	for name, shape := range map[string][]int{
		"model.embed_tokens.weight":               {49152, 576},
		"model.layers.29.self_attn.k_proj.weight": {192, 576},
		"model.norm.weight":                       {576},
	} {
		if !reflect.DeepEqual(got[name].shape, shape) {
			t.Errorf("%s: shape %v, want %v", name, got[name].shape, shape)
		}
	}
}
