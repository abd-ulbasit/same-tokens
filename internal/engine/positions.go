package engine

// Positions is how many positions the model has, counted from 0. Who builds rows
// needs it to refuse a request that cannot fit before starting on it.
func (m *Model) Positions() int { return m.sizes.Positions }
