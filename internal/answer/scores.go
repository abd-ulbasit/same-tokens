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
