package weights

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The parts of the header, each read from the decoder's next tokens.

// tensor reads one tensor's three keys and checks that they agree with each
// other and with the size bytes of numbers in the file.
func tensor(d *json.Decoder, size int) (entry, error) {
	var shape, offsets []int
	dtype := false
	err := object(d, func(key string) error {
		var err error
		switch key {
		case "dtype":
			dtype = true
			err = bfloat16(d)
		case "shape":
			shape, err = wholeNumbers(d)
		case "data_offsets":
			offsets, err = wholeNumbers(d)
		default:
			return fmt.Errorf("unknown key %q, expected dtype, shape and data_offsets", short(key))
		}
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		return nil
	})
	switch {
	case err != nil:
		return entry{}, err
	case !dtype || shape == nil || offsets == nil:
		return entry{}, errors.New("a key is missing, expected dtype, shape and data_offsets")
	case len(offsets) != 2:
		return entry{}, fmt.Errorf("data_offsets %v, expected 2 offsets", offsets)
	}
	e := entry{shape: shape, begin: offsets[0], end: offsets[1]}
	return e, check(e, size)
}

func check(e entry, size int) error {
	switch {
	case e.begin > e.end:
		return fmt.Errorf("data_offsets begin at %d, after its end %d", e.begin, e.end)
	case e.end > size:
		return fmt.Errorf("data_offsets end at %d, past the end of the %d bytes of numbers: is the file cut off?", e.end, size)
	case e.begin%2 != 0 || e.end%2 != 0:
		return fmt.Errorf("data_offsets %d and %d, expected none odd: a number is 2 bytes", e.begin, e.end)
	case len(e.shape) == 0:
		return errors.New("its shape is empty, expected at least one size")
	}
	count := 1
	for _, d := range e.shape {
		if d == 0 {
			return fmt.Errorf("shape %v holds 0", e.shape)
		}
		// Divided, not multiplied, so that the product cannot overflow.
		if d > size/2/count {
			return fmt.Errorf("shape %v asks for more numbers than the %d bytes in the file hold", e.shape, size)
		}
		count *= d
	}
	if e.end-e.begin != 2*count {
		return fmt.Errorf("shape %v expects %d bytes, data_offsets give %d bytes", e.shape, 2*count, e.end-e.begin)
	}
	return nil
}

// bfloat16 reads the number type, which must be the one this package can read.
func bfloat16(d *json.Decoder) error {
	t, err := token(d)
	if err == nil && t != "BF16" {
		err = fmt.Errorf(`got %s, expected "BF16"`, describe(t))
	}
	return err
}

// metadata is free text about the file. It is checked and then dropped.
func metadata(d *json.Decoder) error {
	err := object(d, func(key string) error {
		t, err := token(d)
		if _, text := t.(string); err == nil && !text {
			err = fmt.Errorf("the value of %q is not text", short(key))
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("__metadata__: %w", err)
	}
	return nil
}

// object reads {...} and calls value once for each key, which must read the
// key's value. A key that is there twice is an error.
func object(d *json.Decoder, value func(key string) error) error {
	if err := delimiter(d, '{'); err != nil {
		return err
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := token(d)
		if err != nil {
			return err
		}
		key, ok := t.(string)
		if !ok {
			return fmt.Errorf("got %s, expected a key", describe(t))
		}
		if seen[key] {
			return fmt.Errorf("%q is there twice", short(key))
		}
		seen[key] = true
		if err := value(key); err != nil {
			return err
		}
	}
	return delimiter(d, '}')
}

// maxList is the most numbers in a shape or in data_offsets. A longer list is
// refused while it is read: kept whole, a long one made Parse ask for many times
// the file's size. No tensor of a model has nearly as many sizes.
const maxList = 8

// wholeNumbers reads a list of numbers written with digits alone: no sign, point
// or exponent. The list is not nil, also when it is empty.
func wholeNumbers(d *json.Decoder) ([]int, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	list := []int{}
	for d.More() {
		t, err := token(d)
		if err != nil {
			return nil, err
		}
		written, ok := t.(json.Number)
		// One bit less than an int has, so the number fits and is not negative.
		n, err := strconv.ParseUint(string(written), 10, strconv.IntSize-1)
		if !ok || err != nil {
			return nil, fmt.Errorf("got %s, expected a whole number", describe(t))
		}
		if len(list) == maxList {
			return nil, fmt.Errorf("a list of more than %d numbers", maxList)
		}
		list = append(list, int(n))
	}
	return list, delimiter(d, ']')
}

func delimiter(d *json.Decoder, want json.Delim) error {
	t, err := token(d)
	if err == nil && t != want {
		err = fmt.Errorf("got %s, want %v", describe(t), want)
	}
	return err
}

func token(d *json.Decoder) (json.Token, error) {
	t, err := d.Token()
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errors.New("the JSON ends too soon")
	}
	// The decoder turns half a surrogate pair, such as "\ud800", into U+FFFD
	// without saying so, and two different names could become one. It cannot be
	// told from a U+FFFD that was written, so both are refused.
	if text, ok := t.(string); ok && strings.ContainsRune(text, utf8.RuneError) {
		return nil, fmt.Errorf("the text %q holds U+FFFD, which half a surrogate pair also becomes", short(text))
	}
	return t, err
}

// short cuts text from the header to 40 characters, so that an error stays
// short whatever the file holds. Every error that repeats such text uses it.
func short(s string) string {
	n := 0
	for i := range s {
		if n == 40 {
			return s[:i] + "..."
		}
		n++
	}
	return s
}

// describe says in words what a token is, for an error that wanted another.
func describe(t json.Token) string {
	switch v := t.(type) {
	case nil:
		return "null"
	case json.Delim:
		if v == '[' {
			return "a list"
		}
		if v == '{' {
			return "an object"
		}
		return fmt.Sprintf("%q", rune(v))
	case string:
		return fmt.Sprintf("the text %q", short(v))
	case json.Number:
		return "the number " + short(v.String())
	default:
		return fmt.Sprint(v)
	}
}
