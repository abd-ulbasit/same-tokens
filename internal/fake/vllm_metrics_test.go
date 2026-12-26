package fake

import "testing"

// The wanted texts follow floatToGoString of prometheus_client, the library
// that writes vLLM's page.
func TestVLLMWritesNumbersAsTheRealPage(t *testing.T) {
	t.Parallel()
	for value, want := range map[float64]string{
		0: "0.0", 999999: "999999.0", 1e6: "1e+06", 1234567: "1.234567e+06",
		1798214729.727045: "1.798214729727045e+09",
	} {
		if got := pythonFloat(value); got != want {
			t.Errorf("%f is written %s, want %s", value, got, want)
		}
	}
}
