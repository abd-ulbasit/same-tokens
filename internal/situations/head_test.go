package situations

import (
	"slices"
	"testing"
)

func TestFoldersAreRemovedFromTheCommand(t *testing.T) {
	got := folderless([]string{"/a/b/llama-server", "-m", "../m/q8.gguf", "--model=/x/y.gguf",
		"--alias=name", "-c", "{memory}", "--log", "out/{port}.log", "a=b/c"})
	want := []string{"llama-server", "-m", "q8.gguf", "--model=y.gguf",
		"--alias=name", "-c", "{memory}", "--log", "{port}.log", "c"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestWhatTheMachineSays(t *testing.T) {
	// A block for each processor, as in a real file. The first name is taken.
	info := "processor\t: 0\nmodel name\t: Some CPU @ 2.0GHz\n\nprocessor\t: 1\nmodel name\t: Another CPU\n\n"
	if name, err := modelName(info); err != nil || name != "Some CPU @ 2.0GHz" {
		t.Errorf("%q, %v", name, err)
	}
	if _, err := modelName("processor\t: 0\n"); err == nil {
		t.Error("no error without a name")
	}
	for text, want := range map[string]float64{"{ 1.25 2.00 3.00 }\n": 1.25, "0.50 0.40 0.30 1/200 12\n": 0.5} {
		if got, err := firstNumber(text); err != nil || got != want {
			t.Errorf("%q: %v, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "{ }", "-1 2 3", "busy"} {
		if _, err := firstNumber(text); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
	if name, err := processor(); err != nil || name == "" {
		t.Errorf("%q, %v", name, err)
	}
	if _, err := load(); err != nil {
		t.Error(err)
	}
}
