package fake

import "slices"

// turn makes one call: one written token from every running request, plus the
// questions that are waiting to be read and fit. It returns the requests that
// got a new token; those that are complete have left.
//
// Every request must fit in the memory when it is alone in it.
func (c *core) turn() []*request {
	for len(c.running) < c.slots && len(c.waiting) > 0 {
		c.running = append(c.running, c.waiting[0])
		c.waiting = c.waiting[1:]
	}
	c.makeRoom()
	batch := c.batch()
	if len(batch) == 0 {
		return nil
	}
	c.calls++
	c.busy += distinct(batch)

	var got []*request
	for step := range slices.Chunk(batch, c.limit) {
		c.steps++
		for _, r := range step {
			if c.calculate(r) {
				got = append(got, r)
			}
		}
	}
	c.called(c)
	for _, r := range got {
		if r.done() {
			c.drop(r)
		}
	}
	return got
}

// makeRoom pushes requests out until each one that holds memory has room for one
// more token. The youngest goes first, so the oldest always moves on.
func (c *core) makeRoom() {
	for {
		used, holders, youngest := 0, 0, (*request)(nil)
		for _, r := range c.running {
			if r.inMemory > 0 {
				used, holders, youngest = used+r.inMemory, holders+1, r
			}
		}
		if used+holders <= c.memory {
			return
		}
		c.pushOut(youngest)
	}
}

func (c *core) pushOut(r *request) {
	c.pushed++
	c.lost += c.lose(r)
	r.pushes++
	r.inMemory = 0
}

// batch lists whose tokens the next call calculates, one entry for each token.
// A request that holds memory adds the token it wrote last. One that holds none,
// new or pushed out, adds everything it has, if that fits.
func (c *core) batch() []*request {
	var batch []*request
	free := c.memory
	for _, r := range c.running {
		if r.inMemory > 0 {
			batch = append(batch, r)
			free -= r.inMemory + 1
		}
	}
	for _, r := range c.running {
		if r.inMemory > 0 {
			continue
		}
		// One more than it has, so that it is not pushed out at once.
		if len(r.tokens)+1 > free {
			break // the oldest first: a younger one does not overtake
		}
		free -= len(r.tokens)
		for range r.tokens {
			batch = append(batch, r)
		}
	}
	return batch
}

// calculate puts one more token of r into the memory. When that was the last one
// r has, the model writes the next, and calculate says so.
func (c *core) calculate(r *request) bool {
	if r.inMemory < r.question && r.inMemory == r.counted {
		c.read++
		r.counted++
	}
	r.inMemory++
	if r.inMemory < len(r.tokens) {
		return false
	}
	r.tokens = append(r.tokens, c.write(c, r))
	return true
}

func distinct(batch []*request) int {
	return len(slices.Compact(slices.Clone(batch))) // entries of one request are together
}
