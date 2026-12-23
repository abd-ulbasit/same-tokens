package situations

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// fakeserver is the path of cmd/fakeserver, built once for all tests.
var fakeserver string

func TestMain(m *testing.M) {
	if kind := os.Getenv(asServer); kind != "" {
		fmt.Fprintln(os.Stderr, serveAs(kind))
		os.Exit(1)
	}
	folder, err := os.MkdirTemp("", "situations")
	if err != nil {
		panic(err)
	}
	fakeserver = filepath.Join(folder, "fakeserver")
	build := exec.Command("go", "build", "-o", fakeserver, "../../cmd/fakeserver")
	if said, err := build.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("building the fake server: %v: %s", err, said))
	}
	code := m.Run()
	os.RemoveAll(folder)
	os.Exit(code)
}
