package fake

import (
	"flag"
	"os"
	"testing"
)

// Most of these tests wait: for the cost of a call, and before the last token of
// a stream. So many more run side by side than the machine has threads, unless
// -parallel says otherwise. Those that need requests to overlap hold the
// first call back until all are there (held_test.go).
func TestMain(m *testing.M) {
	flag.Parse()
	told := false
	// -fuzz takes the same number for its workers, and those do not wait.
	flag.Visit(func(f *flag.Flag) { told = told || f.Name == "test.parallel" || f.Name == "test.fuzz" })
	if !told {
		if err := flag.Set("test.parallel", "48"); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}
