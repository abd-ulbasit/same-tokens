package verdict

// The reference files are written by Python, which puts spaces where Go would
// not, so report's way of reading strictly (write again, compare) does not work
// for them. encoding/json alone silently accepts a doubled key, a key in other
// upper and lower case, a missing key, null, and a number too small to hold.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// whole reads a file that must be one JSON value and nothing after it. What it
// returns is valid JSON, so the functions below cannot meet broken text.
func whole(rd io.Reader) (json.RawMessage, error) {
	data, err := io.ReadAll(rd)
	if err != nil {
		return nil, err
	}
	// The offset counts the byte that was wrong, which may be an end of line.
	var all json.RawMessage
	err = json.Unmarshal(data, &all)
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		newline := []byte("\n")
		before := bytes.TrimSuffix(data[:syntax.Offset], newline)
		return nil, fmt.Errorf("line %d: %w", bytes.Count(before, newline)+1, err)
	}
	return all, nil
}

// record is one JSON object with known keys. err keeps the first thing that was
// wrong with a value, so that the caller can read all keys and look once.
type record struct {
	values map[string]json.RawMessage
	err    error
}

// object reads raw as an object that holds each required key once, may hold the
// optional ones, and nothing else. No value of it may be null.
func object(raw json.RawMessage, required []string, optional ...string) (*record, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if first, _ := d.Token(); first != json.Delim('{') {
		return nil, errors.New("not an object")
	}
	found := map[string]json.RawMessage{}
	for d.More() {
		token, _ := d.Token()
		key := token.(string)
		var value json.RawMessage
		_ = d.Decode(&value)
		if _, twice := found[key]; twice {
			return nil, fmt.Errorf("the key %q is there twice", key)
		}
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			return nil, fmt.Errorf("unknown key %q", key)
		}
		if string(value) == "null" {
			return nil, fmt.Errorf("%q is null", key)
		}
		found[key] = value
	}
	for _, key := range required {
		if _, ok := found[key]; !ok {
			return nil, fmt.Errorf("the key %q is missing", key)
		}
	}
	return &record{values: found}, nil
}

func (r *record) keep(key string, err error) {
	if r.err == nil && err != nil {
		r.err = fmt.Errorf("%s: %w", key, err)
	}
}

func (r *record) text(key string) string {
	var s string
	r.keep(key, json.Unmarshal(r.values[key], &s))
	return s
}

func (r *record) int(key string) int {
	n, err := toInt(r.values[key])
	r.keep(key, err)
	return n
}

func (r *record) float(key string, bits int) float64 {
	x, err := toFloat(r.values[key], bits)
	r.keep(key, err)
	return x
}

// list gives the entries of a list that has at least one.
func (r *record) list(key string) []json.RawMessage {
	var entries []json.RawMessage
	err := json.Unmarshal(r.values[key], &entries)
	if err == nil && len(entries) == 0 {
		err = errors.New("an empty list")
	}
	r.keep(key, err)
	return entries
}

// toInt refuses 1.0, 1e3, "1" and what does not fit.
func toInt(raw json.RawMessage) (int, error) {
	n, err := strconv.Atoi(string(raw))
	if err != nil {
		return n, fmt.Errorf("%.30s is not a whole number that fits", raw)
	}
	return n, nil
}

// toFloat also refuses a number so small that it would silently become 0.
func toFloat(raw json.RawMessage, bits int) (float64, error) {
	text := string(raw)
	x, err := strconv.ParseFloat(text, bits)
	digits, _, _ := strings.Cut(strings.ToLower(text), "e")
	if err != nil || x == 0 && strings.ContainsAny(digits, "123456789") {
		return x, fmt.Errorf("%.30s is not a number that a float%d holds", text, bits)
	}
	return x, nil
}
