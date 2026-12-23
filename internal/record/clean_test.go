package record

import (
	"bytes"
	"os"
	"testing"
	"unicode/utf8"
)

// Paths into a home are built from two parts, so that this file holds none.
var (
	unixHome = "/" + "Users/someone"
	linux    = "/" + "home/someone"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"plain words, 3 / 8 and org/model":        "plain words, 3 / 8 and org/model",
		"open " + unixHome + "/m.gguf: no such":   "open (path): no such",
		"open " + unixHome + "/My Models/a b: no": "open (path): no",
		`exec "` + linux + `/bin/server": denied`: `exec "(path)": denied`,
		"--log=/tmp/x/server.log":                 "--log=(path)",
		"from /opt/lib/x.so\nnext":                "from (path)\nnext",
		"file://" + unixHome + "/x":               "(path)",
		"see file:///etc/hosts":                   "see (path)",
		`C:\` + `Users\Some One\x.gguf: gone`:     "(path): gone",
		"d:/models/x.gguf":                        "(path)",
		`c:\` + `users\someone`:                   "(path)",
		`\\server\share\x`:                        "(path)",
		"~/x and ~someone/y":                      "(path)",
		"in relative/" + "home/someone/x":         "in (path)",
		"/Volumes/Disk of Someone/x":              "(path)",
		"/private/var/folders/ab/T/x":             "(path)",
		"/root/.cache":                            "(path)",
		`Get "http://127.0.0.1:80/health": EOF`:   `Get "http:(path)": EOF`,
		"dial my-mac.local: refused by my-mac":    "dial (host): refused by (host)",
		"bad \xff\xfe byte":                       "bad (not UTF-8) byte",
	} {
		if got := clean(in, "my-mac.local"); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
	for _, host := range []string{"", "host", "path"} {
		if got := clean("(path) (host)", host); got != "(path) (host)" {
			t.Errorf("host %q: got %q", host, got)
		}
	}
}

// The name is not printed: a test log may be public.
func TestCleanHidesThisComputer(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if got := Clean("on " + host); got != "on (host)" {
		t.Errorf("the host name was not replaced, %d bytes left", len(got))
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{"", "open " + unixHome + "/a b: no", "x~/" + linux, `"C:/a" \\b\c file://d`, "a: /b:/c /\xff",
		`\` + "Users/x", "/Volumes//root/:~/", "\t~x/\n/var/folders/"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := Clean(text)
		if homePath.MatchString(got) || !utf8.ValidString(got) {
			t.Errorf("Clean(%q) = %q", text, got)
		}
		if again := Clean(got); again != got {
			t.Errorf("Clean twice on %q: %q then %q", text, got, again)
		}
		// What Clean gives, a results file can carry.
		r := Record{Head: Head{Format: 1}, Runs: []Run{{Problem: got}}}
		var b bytes.Buffer
		if err := Write(&b, r); err != nil {
			t.Fatalf("Write after Clean(%q): %v", text, err)
		}
		back, err := Read(&b)
		if err != nil || back.Runs[0].Problem != got {
			t.Errorf("Clean(%q): read back %+v, %v", text, back, err)
		}
	})
}
