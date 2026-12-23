package fake

// The lines of llama.cpp's log that the tool reads, in the form build b13647
// writes them with -lv 4.

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"
)

func writeLog(w io.Writer, lines []string) {
	for _, line := range lines {
		fmt.Fprintf(w, "0.00.000.000 I %s\n", line)
	}
}

// writeLate writes the same bytes as writeLog, in two parts that need not end
// at the end of a line, each after a wait.
func writeLate(w io.Writer, lines []string, wait time.Duration) {
	var all strings.Builder
	writeLog(&all, lines)
	half := all.Len() / 2
	for _, part := range []string{all.String()[:half], all.String()[half:]} {
		time.Sleep(wait) // the lateness is the point, nothing to observe
		// A log that cannot be written is one that is never complete.
		_, _ = io.WriteString(w, part)
	}
}

func logLines(o Options) []string {
	return []string{
		fmt.Sprintf("cmn  common_param: common_params_print_info: build 1 (fake) with %s for %s %s",
			runtime.Version(), runtime.GOOS, runtime.GOARCH),
		fmt.Sprintf("cmn  common_param: system_info: n_threads = 1 (n_threads_batch = 1) / %d | CPU : FAKE = 1 | ",
			runtime.NumCPU()),
		fmt.Sprintf("llama_context: n_ubatch              = %d", o.Limit),
		"llama_context: kv_unified            = true",
		fmt.Sprintf("llama_kv_cache: size =    0.00 MiB (%6d cells,  30 layers,  %d/1 seqs), "+
			"K (f16):    0.00 MiB, V (f16):    0.00 MiB", o.Memory, o.Slots),
		// llama.cpp says this after its settings, and after it says it is ready.
		"srv  server_run_i: model loaded",
	}
}
