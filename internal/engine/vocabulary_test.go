package engine

import "testing"

// The last token it names is one Step takes, the next one is not.
func TestVocabulary(t *testing.T) {
	m := tinyModel(t)
	rows := question(t, Tiny, []int{m.Vocabulary() - 1}, 1)
	step(t, m, rows, 1)
	rows[0].Token = m.Vocabulary()
	if _, err := m.Step(rows, 1); err == nil {
		t.Errorf("token %d was taken", m.Vocabulary())
	}
}
