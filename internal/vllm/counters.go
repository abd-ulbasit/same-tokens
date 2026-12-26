package vllm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// Counters reads /metrics. Each counter must be there once, whole and not
// negative: a counter taken to be 0 would pass for "nothing was pushed out".
func (c Client) Counters(ctx context.Context) (record.Counters, error) {
	counters, err := c.counters(ctx)
	if err != nil {
		return record.Counters{}, fmt.Errorf("reading the counters of port %d: %w", c.Port, err)
	}
	return counters, nil
}

func (c Client) counters(ctx context.Context) (record.Counters, error) {
	response, err := c.send(ctx, http.MethodGet, "/metrics", nil)
	if err != nil {
		return record.Counters{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return record.Counters{}, fmt.Errorf("the reply was cut off: %w", err)
	}
	return parseCounters(string(body))
}

// startName is the line that holds the start mark, of the process that answers.
const startName = "process_start_time_seconds"

// parseCounters reads a page of lines "name{labels} value". The labels are
// passed over, so two engines or two models are a name twice.
func parseCounters(text string) (record.Counters, error) {
	// A cut inside the last line would leave a smaller number that looks fine.
	if !strings.HasSuffix(text, "\n") {
		return record.Counters{}, errors.New("the text does not end with a new line: cut off")
	}
	values := map[string][]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		end := strings.IndexAny(line, "{ ")
		if strings.HasPrefix(line, "#") || end < 0 {
			continue
		}
		rest := line[end:]
		if at := strings.LastIndex(rest, "}"); at >= 0 {
			rest = rest[at+1:]
		}
		values[line[:end]] = append(values[line[:end]], strings.TrimSpace(rest))
	}
	return countersOf(values)
}

func countersOf(values map[string][]string) (record.Counters, error) {
	var counters record.Counters
	var cached, queries int64
	// The start mark is only compared, so it is kept as it is written.
	start, err := one(values, startName)
	if err != nil {
		return record.Counters{}, err
	}
	counters.Start = start
	for _, wanted := range []struct {
		name string
		into *int64
	}{
		{"iteration_tokens_total_count", &counters.Calls}, // one for each step that gave a token
		{"prompt_tokens_total", &counters.Read},
		{"generation_tokens_total", &counters.Written},
		{"num_preemptions_total", &counters.Pushed},
		{"prompt_tokens_cached_total", &cached},
		{"prefix_cache_queries_total", &queries}, // a cache that is off is never asked
	} {
		value, err := one(values, "vllm:"+wanted.name)
		if err == nil {
			*wanted.into, err = wholeNumber(value)
		}
		if err != nil {
			return record.Counters{}, fmt.Errorf("the counter vllm:%s: %w", wanted.name, err)
		}
	}
	counters.Cached = cached + queries
	return counters, nil
}

func one(values map[string][]string, name string) (string, error) {
	switch found := values[name]; {
	case len(found) == 0:
		return "", fmt.Errorf("%s is missing", name)
	case len(found) > 1:
		return "", fmt.Errorf("%s is there twice", name)
	case found[0] == "":
		return "", fmt.Errorf("%s has no value", name)
	default:
		return found[0], nil
	}
}

// The library writes a number as "354.0", and from a million on as
// "1.234567e+06" or "1e+06", with every digit, so neither is rounded.
var written = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(e\+[0-9]+)?$`)

// exact is the first number from which a float64 no longer holds every whole one.
const exact = 1 << 53

func wholeNumber(value string) (int64, error) {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || !written.MatchString(value) || number != math.Trunc(number) || number >= exact {
		return 0, fmt.Errorf("%s is not a whole number of 0 or more that is kept exactly", client.Short([]byte(value)))
	}
	return int64(number), nil
}
