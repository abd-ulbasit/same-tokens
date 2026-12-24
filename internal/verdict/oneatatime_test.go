package verdict

import (
	"testing"

	"github.com/abd-ulbasit/same-tokens/internal/report"
)

// Milestone 2 judges answers one at a time on the safe path. A run that says it
// broke rule 1, or that answered several questions at once, is neither.
func TestRunsAndSpeedRefuseOtherKindsOfRun(t *testing.T) {
	want := example(t)
	for _, c := range []struct {
		name, says string
		spoil      func(*report.Run)
	}{
		{"broke rule 1", `it says broken "rule 1"`, func(r *report.Run) { r.Broken = "rule 1" }},
		{"together", `it says broken "" and 1 requests together`, func(r *report.Run) { r.Together = 1 }},
	} {
		for i, which := range []string{"first run: ", "second run: "} {
			runs := []report.Run{honest(want, 1, 7), honest(want, 4, 3)}
			c.spoil(&runs[i])
			says(t, c.name, Runs(want, runs[0], runs[1]), which+c.says)
		}
		speed := apart(threeRuns(1))
		c.spoil(&speed[1])
		decision, err := Speed(speedReference16(), speed)
		says(t, c.name+", speed", err, "speed-002.json", c.says)
		if decision != "" {
			t.Errorf("%s: decided %q", c.name, decision)
		}
	}
}
