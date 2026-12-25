package situations

import (
	"fmt"
	"strings"
	"testing"
)

// armCore is one block of /proc/cpuinfo on Linux on arm64, as the kernel's
// arch/arm64/kernel/cpuinfo.c prints it.
func armCore(n int, implementer, variant, part, revision string) string {
	return fmt.Sprintf("processor\t: %d\nBogoMIPS\t: 48.00\nFeatures\t: fp asimd\nCPU implementer\t: %s\n"+
		"CPU architecture: 8\nCPU variant\t: %s\nCPU part\t: %s\nCPU revision\t: %s\n\n", n, implementer, variant, part, revision)
}

func TestAnArmProcessorIsNamedByItsNumbers(t *testing.T) {
	big := []string{"0x41", "0x4", "0xd0b", "0"}
	little := []string{"0x41", "0x2", "0xd05", "0"}
	core := func(n int, c []string) string { return armCore(n, c[0], c[1], c[2], c[3]) }
	name := func(info string) string {
		t.Helper()
		got, err := modelName(info)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	one := name(core(0, big) + core(1, big))
	if want := "arm64 implementer 0x41 part 0xd0b variant 0x4 revision 0"; one != want {
		t.Errorf("one kind of core: %q, want %q", one, want)
	}
	// Each of the four numbers makes another type.
	for i, other := range []string{"0x42", "0x3", "0xd0c", "1"} {
		changed := append([]string(nil), big...)
		changed[i] = other
		if name(core(0, changed)) == one {
			t.Errorf("number %d changed, the name did not", i)
		}
	}
	// Two kinds of cores: both are named, in whatever order and number.
	two := name(core(0, little) + core(1, big))
	if want := "arm64 implementer 0x41 part 0xd05 variant 0x2 revision 0 + " + one[len("arm64 "):]; two != want {
		t.Errorf("two kinds: %q, want %q", two, want)
	}
	if again := name(core(0, big) + core(1, little) + core(2, little)); again != two {
		t.Errorf("another order: %q, want %q", again, two)
	}
	// A process with the 32-bit personality gets a "model name" too, which says
	// the revision and no more.
	compat := strings.Replace(core(0, big), "BogoMIPS", "model name\t: ARMv8 Processor rev 0 (v8l)\nBogoMIPS", 1)
	if got := name(compat); got != one {
		t.Errorf("with a model name: %q", got)
	}
}

func TestAnArmProcessorThatCannotBeToldApart(t *testing.T) {
	good := armCore(0, "0x41", "0x4", "0xd0b", "0")
	for what, c := range map[string]struct{ info, says string }{
		// Docker on a Mac, in its virtual machine.
		"a hidden part":      {armCore(0, "0x61", "0x0", "0x000", "0"), "virtual machine"},
		"one hidden of two":  {good + armCore(1, "0x61", "0x0", "0x000", "0"), "virtual machine"},
		"no implementer":     {armCore(0, "0x00", "0x0", "0xd0b", "0"), "virtual machine"},
		"a number is absent": {strings.Replace(good, "CPU variant", "other", 1), "CPU variant"},
		"a core without any": {good + "processor\t: 1\nBogoMIPS\t: 48.00\n\n", "CPU implementer"},
	} {
		name, err := modelName(c.info)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %q, %v; want an error with %q", what, name, err, c.says)
		}
	}
}
