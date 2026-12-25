package answer

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
)

// Choose picks the token for position, which counts from the first token of the
// question. Temperature 0 is Best. Above 0 each token has the share
// e^(score/temperature) of the whole, and Random says how far along the shares
// to go. The order of every sum is part of the answer: token 0 first, both times.
//
// It panics on what cannot be asked. engine.Step refuses scores that are not
// finite before; here nothing looks for them. Above 0, NaN and +Inf leave no
// token, which panics, and -Inf has weight 0. At 0 Best names a token anyway.
func Choose(scores []float32, temperature float64, seed uint64, position int) int {
	// Negative, NaN ("not at least 0") or infinite, which JSON cannot even hold.
	if len(scores) == 0 || !(temperature >= 0) || math.IsInf(temperature, 1) || position < 0 {
		panic(fmt.Sprintf("answer: choosing from %d scores at temperature %v, position %d", len(scores), temperature, position))
	}
	best := Best(scores)
	if temperature == 0 {
		return best
	}
	// Taken from the highest score, no weight is above 1: a low temperature
	// gives weights of 0 and never infinity.
	weights := make([]float32, len(scores))
	var total float64
	for token, score := range scores {
		// Rounded to 32 bits: Exp differs in 64 bits between processors.
		weights[token] = float32(math.Exp((float64(score) - float64(scores[best])) / temperature))
		total += float64(weights[token])
	}
	// float64() forbids joining this product with a sum into one step.
	target := float64(Random(seed, position) * total)
	var running float64
	for token, weight := range weights {
		running += float64(weight)
		if running > target {
			return token
		}
	}
	// Random is below 1 and running ends at total, so this cannot be reached.
	panic(fmt.Sprintf("answer: choosing: no token above %v of %v", target, total))
}

// Random is the number for one position of one answer, from 0 up to, not
// including, 1: the 53 highest bits of SHA-256 over seed and position. It keeps
// no state, so another engine gets the same number for the same position.
func Random(seed uint64, position int) float64 {
	var given [16]byte
	binary.LittleEndian.PutUint64(given[:8], seed)
	binary.LittleEndian.PutUint64(given[8:], uint64(position))
	sum := sha256.Sum256(given[:])
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}
