package engine

// Positions is how many positions the model has, counted from 0. Who builds rows
// needs it to refuse a request that cannot fit before starting on it.
func (m *Model) Positions() int { return m.sizes.Positions }

// Vocabulary is how many tokens the model knows, numbered from 0. Who takes a
// request needs it to refuse another number before a step fails on it.
func (m *Model) Vocabulary() int { return m.sizes.Vocabulary }
