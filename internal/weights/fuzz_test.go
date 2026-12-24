package weights

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

// FuzzParse starts from every refused file and a good one. Whatever is accepted
// is read a second time, the plain way, and compared: every tensor is as long as
// its shape says and every byte of numbers belongs to exactly one of them.
func FuzzParse(f *testing.F) {
	for _, c := range bad {
		f.Add(c.file)
	}
	f.Add(file(`{"__metadata__":{"a":"b"},`+oneTensor("b", "[1]", "[4,6]")+","+oneTensor("a", "[2,1]", "[0,4]")+"} ", 1, 2, 3, 4, 5, 6))
	f.Fuzz(func(t *testing.T, in []byte) {
		got, err := Parse(in)
		if err != nil {
			return
		}
		n := binary.LittleEndian.Uint64(in)
		header, data := in[8:8+n], in[8+n:]
		var plain map[string]json.RawMessage
		if err := json.Unmarshal(header, &plain); err != nil {
			t.Fatalf("accepted a header that is not JSON: %v", err)
		}
		delete(plain, "__metadata__")
		if len(plain) != len(got) {
			t.Fatalf("%d tensors, the header names %d", len(got), len(plain))
		}
		used := make([]int, len(data))
		for name, raw := range plain {
			var at struct {
				Offsets []int `json:"data_offsets"`
			}
			if err := json.Unmarshal(raw, &at); err != nil {
				t.Fatal(err)
			}
			checkTensor(t, name, got[name], data, at.Offsets, used)
		}
		for i, times := range used {
			if times != 1 {
				t.Fatalf("byte %d of the numbers is used %d times", i, times)
			}
		}
	})
}

func checkTensor(t *testing.T, name string, got Tensor, data []byte, offsets, used []int) {
	product := 1
	for _, d := range got.Shape {
		product *= d
	}
	begin, end := offsets[0], offsets[1]
	if len(got.Shape) == 0 || len(got.Values) != product || end-begin != 2*product {
		t.Fatalf("%q: %d numbers, shape %v, bytes %d to %d", name, len(got.Values), got.Shape, begin, end)
	}
	for i, v := range got.Values {
		at := begin + 2*i
		used[at]++
		used[at+1]++
		if math.Float32bits(v) != uint32(binary.LittleEndian.Uint16(data[at:]))<<16 {
			t.Fatalf("%q: number %d is not the bytes at %d", name, i, at)
		}
	}
}
