package llama

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/same-tokens/internal/client"
	"github.com/abd-ulbasit/same-tokens/internal/record"
)

// before is what b13647 writes ahead of a message: the time and level of -lv 4,
// then names such as "cmn  common_param:". Anchoring to it keeps a line that
// only quotes a setting, say in the model's metadata, from counting.
const before = `^(?:[0-9][0-9.]* [A-Z] )?(?:[a-z]+ +)?(?:\w+: )*`

const loaded = "model loaded"

// settings are the lines of the log that are read. Each group is the value.
var settings = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"build", regexp.MustCompile(before + `(build \d+ .*)`)},
	{"system_info", regexp.MustCompile(before + `(system_info: .*)`)},
	{"CPU backend", regexp.MustCompile(before + `loaded CPU backend from (.*)`)},
	{"n_ubatch", regexp.MustCompile(before + `n_ubatch += (.*)`)},
	{"kv_unified", regexp.MustCompile(before + `kv_unified += (.*)`)},
	// Not a setting: llama.cpp writes it after all of them, see ReadLog.
	{loaded, regexp.MustCompile(before + `(model loaded)$`)},
	// "8/1 seqs": 8 requests share 1 stream. Without -kvu it is "8/8 seqs".
	{"streams", regexp.MustCompile(before + `size = .* \d+/(\d+) seqs\)`)},
}

// ReadLog fills what the log knows: Build, Info, Backend, LargestStep,
// SharedMemory and Streams. A setting that is not in the log stays empty, 0 or
// false, and judge refuses then. It is never guessed from the command line.
//
// complete says that the line "model loaded" is there. llama.cpp answers that it
// is ready before its log holds the settings, which a thread of its own writes,
// in order. So without that line, what is missing may only be late.
func ReadLog(log io.Reader) (server record.Server, complete bool, err error) {
	found := map[string]string{}
	lines := bufio.NewReader(log)
	for {
		line, err := lines.ReadString('\n')
		if errors.Is(err, io.EOF) {
			// A last line without its end may be half written, "5" for "512".
			server, err = serverOf(found)
			return server, err == nil && found[loaded] != "", err
		}
		if err != nil {
			return record.Server{}, false, fmt.Errorf("reading the server's log: %w", err)
		}
		if err := note(found, strings.TrimRight(line, " \r\n")); err != nil {
			return record.Server{}, false, fmt.Errorf("reading the server's log: %w", err)
		}
	}
}

// Settings is ReadLog: llama.cpp says its settings only in its log, so there is
// nothing to ask it and ctx is not used.
func (c Client) Settings(_ context.Context, log io.Reader) (record.Server, bool, error) {
	return ReadLog(log)
}

// note keeps the setting a line holds, if any, and refuses a second value.
func note(found map[string]string, line string) error {
	for _, setting := range settings {
		match := setting.pattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		value := match[1]
		if setting.name == "CPU backend" {
			// Base name only: the folder can be somebody's home.
			value = value[strings.LastIndexAny(value, `/\`)+1:]
		}
		if old, seen := found[setting.name]; seen && old != value {
			return fmt.Errorf("%s is there twice, as %s and as %s", setting.name, client.Short([]byte(old)), client.Short([]byte(value)))
		}
		found[setting.name] = value
	}
	return nil
}

func serverOf(found map[string]string) (record.Server, error) {
	server := record.Server{Build: found["build"], Info: found["system_info"], Backend: found["CPU backend"]}
	for name, into := range map[string]*int{"n_ubatch": &server.LargestStep, "streams": &server.Streams} {
		value, seen := found[name]
		if !seen {
			continue
		}
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 {
			return record.Server{}, fmt.Errorf("reading the server's log: %s is %s, want 1 or more", name, client.Short([]byte(value)))
		}
		*into = number
	}
	switch value, seen := found["kv_unified"]; {
	case value == "true":
		server.SharedMemory = true
	case seen && value != "false":
		return record.Server{}, fmt.Errorf("reading the server's log: kv_unified is %s, want true or false", client.Short([]byte(value)))
	}
	return server, nil
}
