package vllm

// The settings, read from two lines of the log.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

const before = `^\(%s pid=\d+\) INFO \d\d-\d\d \d\d:\d\d:\d\d \[%s\.py:\d+\] `

var (
	// configLine has the version and, after "with config:", what the engine took.
	configLine = regexp.MustCompile(fmt.Sprintf(before, "EngineCore", "core") +
		`Initializing a V1 LLM engine \((v[\w.+]+)\) with config: (.*)$`)
	// argsLine has what the command set to other than the default, as a Python
	// dictionary.
	argsLine = regexp.MustCompile(fmt.Sprintf(before, "APIServer", "startup") + `non-default args: \{(.*)\}$`)
	// startedLine is written after both, before /health answers.
	startedLine = regexp.MustCompile(`^INFO: +Application startup complete\.$`)
)

// words are what goes into Info, in this order: the first five from the line of
// the config, the last two from that of the arguments.
var words = []string{"dtype", "max_seq_len", "seed", "enable_prefix_caching", "speculative_config",
	"max_num_batched_tokens", "async_scheduling"}

const fromArgs = 5 // words[fromArgs:] come from the arguments

// Settings reads the log; the server is not asked and ctx is not used. complete
// says that the line that ends the start is there, so that nothing more is
// coming. A word that is not in the log by then is left out of Info, for package
// judge to refuse. It is never guessed from the command line.
func (c Client) Settings(_ context.Context, log io.Reader) (record.Server, bool, error) {
	found := map[string]string{}
	err := eachLine(log, func(_ int, line string) error { return note(found, line) })
	if err != nil {
		return record.Server{}, false, fmt.Errorf("reading the settings in the server's log: %w", err)
	}
	var info []string
	for _, word := range words {
		if value, there := found[word]; there {
			// A value can name a folder.
			info = append(info, word+"="+record.Clean(value))
		}
	}
	server := record.Server{Info: strings.Join(info, " ")}
	if version, there := found["build"]; there {
		server.Build = "vLLM " + version
	}
	_, complete := found[startedKey]
	return server, complete, nil
}

// startedKey marks in what was found that the line that ends the start was seen.
const startedKey = "started"

// note keeps what one of these lines says, and refuses a second value.
func note(found map[string]string, line string) error {
	if startedLine.MatchString(line) {
		found[startedKey] = ""
		return nil
	}
	if match := configLine.FindStringSubmatch(line); match != nil {
		if err := keep(found, "build", match[1]); err != nil {
			return err
		}
		return keepWords(found, match[2], "=", words[:fromArgs])
	}
	if match := argsLine.FindStringSubmatch(line); match != nil {
		return keepWords(found, match[1], ":", words[fromArgs:])
	}
	return nil
}

// keepWords keeps the values of the wanted keys in a list of "key=value" or
// "'key': value".
func keepWords(found map[string]string, list, between string, wanted []string) error {
	parts, err := split(list)
	if err != nil {
		return err
	}
	for _, part := range parts {
		key, value, _ := strings.Cut(part, between)
		key = strings.Trim(strings.TrimSpace(key), "'")
		for _, word := range wanted {
			if key == word {
				if err := keep(found, key, strings.TrimSpace(value)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// keep refuses a key that was there before with another value, or, within one
// line, at all: which of the two the server took is not known.
func keep(found map[string]string, key, value string) error {
	if old, seen := found[key]; seen && old != value {
		return fmt.Errorf("%s is there twice, as %s and as %s", key, client.Short([]byte(old)), client.Short([]byte(value)))
	}
	found[key] = value
	return nil
}

// split cuts a list at its commas, but not at one inside brackets or quotes,
// which Python writes around the parts of a longer value.
func split(list string) ([]string, error) {
	var parts []string
	depth, from, quote := 0, 0, byte(0)
	for i := 0; i < len(list) && depth >= 0; i++ {
		switch c := list[i]; {
		case quote != 0 && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case strings.IndexByte("([{", c) >= 0:
			depth++
		case strings.IndexByte(")]}", c) >= 0:
			depth--
		case c == ',' && depth == 0:
			parts, from = append(parts, list[from:i]), i+1
		}
	}
	if depth != 0 || quote != 0 {
		return nil, errors.New("a bracket or a quote does not close")
	}
	return append(parts, list[from:]), nil
}
