// Package answer turns the scores of one token into what an answer is made of:
// the next token, by its scores alone or by chance, and the fingerprint. It
// exists so that there is one way to choose and one to fingerprint, whoever asked for the scores: the line of
// requests, or a test that goes to the engine directly.
//
// If it were wrong, a right engine would still give wrong answers: another token
// than the best one, or a fingerprint that does not change when the scores do.
package answer

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
)

// Best is the token with the highest score, the lowest token number on a tie.
func Best(scores []float32) int {
	best := 0
	for token, v := range scores {
		if v > scores[best] {
			best = token
		}
	}
	return best
}

// Fingerprint is the first 8 bytes of SHA-256 over the raw bits of the scores,
// lowest byte first, in hex. The bits, not the values: +0 and -0 are equal and
// still another result of the sums.
func Fingerprint(scores []float32) string {
	raw := make([]byte, 4*len(scores))
	for i, v := range scores {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(v))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}
