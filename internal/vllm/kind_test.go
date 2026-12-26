package vllm

import (
	"slices"
	"testing"
)

// The words of the design: a name, blocks of 32 tokens of which one is kept
// back, no limit, the six numbers it never says, and a log to add up.
func TestKind(t *testing.T) {
	unsaid := []string{"CachedEach", "Lost", "Drafts", "LargestStep", "SharedMemory", "Streams"}
	if Kind.Name != "vllm" || Kind.Block != 32 || Kind.Kept != 1 || Kind.Limit || Kind.Fresh ||
		!slices.Equal(Kind.Unsaid, unsaid) || Kind.Steps == nil {
		t.Errorf("%+v", Kind)
	}
	if c, ok := Kind.New(17).(Client); !ok || c.Port != 17 {
		t.Errorf("%+v", c)
	}
}
