package llama

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	// Despite its name the header is not a date. It is only compared.
	start := response.Header.Get("Process-Start-Time-Unix")
	if start == "" {
		return record.Counters{}, errors.New("no Process-Start-Time-Unix header")
	}
	return parseCounters(start, string(body))
}

func parseCounters(start, text string) (record.Counters, error) {
	// A cut inside the last line would leave a smaller number that looks fine.
	if !strings.HasSuffix(text, "\n") {
		return record.Counters{}, errors.New("the text does not end with a new line: cut off")
	}
	values := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] != "#" {
			if _, twice := values[fields[0]]; twice {
				return record.Counters{}, fmt.Errorf("%s is there twice", client.Short([]byte(fields[0])))
			}
			values[fields[0]] = fields[1]
		}
	}
	counters := record.Counters{Start: start}
	for _, wanted := range []struct {
		name string
		into *int64
	}{
		{"n_decode_total", &counters.Calls},
		{"prompt_tokens_total", &counters.Read},
		{"prompt_tokens_cached_total", &counters.Cached},
		{"tokens_predicted_total", &counters.Written},
		{"kv_preemptions_total", &counters.Pushed},
		{"kv_preempted_tokens_total", &counters.Lost},
		{"spec_decode_num_drafts_total", &counters.Drafts},
	} {
		value, found := values["llamacpp:"+wanted.name]
		if !found {
			return record.Counters{}, fmt.Errorf("the counter llamacpp:%s is missing", wanted.name)
		}
		number, err := wholeNumber(value)
		if err != nil {
			return record.Counters{}, fmt.Errorf("the counter llamacpp:%s: %w", wanted.name, err)
		}
		*wanted.into = number
	}
	return counters, nil
}

// b13647 prints whole numbers in full. Anything else is refused, also a whole
// number with an exponent, which may have been rounded: 1.23457e+06.
var digits = regexp.MustCompile(`^[0-9]+$`)

func wholeNumber(value string) (int64, error) {
	if !digits.MatchString(value) {
		return 0, fmt.Errorf("%s is not a whole number of 0 or more, written in full", client.Short([]byte(value)))
	}
	return strconv.ParseInt(value, 10, 64)
}
