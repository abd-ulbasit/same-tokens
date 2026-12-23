package fake

// vocabulary is how many different tokens there are: 0 to vocabulary-1.
const vocabulary = 49152

// next is the model. The token after a list of tokens depends on all of them and
// their order, so a lost, doubled or changed token changes what follows.
func next(tokens []int) int {
	h := uint64(14695981039346656037) // FNV-1a, one token at a time
	for _, token := range tokens {
		h = (h ^ uint64(token+1)) * 1099511628211
	}
	// The low bits of an FNV hash depend only on low bits of what went in, so
	// the high bits are mixed down before the remainder is taken.
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return int(h % vocabulary)
}
