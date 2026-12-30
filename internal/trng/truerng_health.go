package trng

import (
	"errors"
	"math"
)

// The TrueRNG whitens its bits before sending them, so nothing here can measure
// the noise source itself. These checks catch a key that is stuck, repeats
// itself, or sends visibly uneven bytes.
const (
	trueWindow   = 1 << 16 // bytes
	trueMinimum  = 0.9     // measured min-entropy per bit; good output stays near 0.97
	trueExpected = 0.97    // typical for 65536 perfectly random bytes
	trueClaim    = 0.5     // entropy credited to each output bit
)

var errRepeated = errors.New("health check: the key sent the same data twice")

type trueHealth struct {
	window [trueWindow]byte
	counts [256]int
	total  uint64 // bytes
	last   [BlockBits / 8]byte
}

func (h *trueHealth) block(in *[BlockBits]byte, raw []byte) error {
	copy(raw, in[:])
	var block [BlockBits / 8]byte
	for i, b := range in {
		block[i/8] |= b << (7 - i%8)
	}
	if h.total > 0 && block == h.last {
		return errRepeated
	}
	h.last = block
	for _, b := range block {
		slot := &h.window[h.total%trueWindow]
		if h.total >= trueWindow {
			h.counts[*slot]--
		}
		*slot = b
		h.counts[b]++
		h.total++
	}
	return nil
}

func (h *trueHealth) entropyPerBit() float64 {
	if h.total == 0 {
		return 0
	}
	most := 0
	for _, c := range h.counts {
		most = max(most, c)
	}
	return -math.Log2(float64(most)/float64(min(h.total, trueWindow))) / 8
}

func (h *trueHealth) ok() bool {
	return h.total >= trueWindow && h.entropyPerBit() >= trueMinimum
}

func (h *trueHealth) resync(*[BlockBits]byte) {}
func (h *trueHealth) blockOnTarget() bool     { return true }
func (h *trueHealth) usableEntropy() int      { return BlockBits * trueClaim }
func (h *trueHealth) seen() uint64            { return h.total * 8 }

// unpack spreads bytes into bits, the first bit of each byte first.
func unpack(block *[BlockBits / 8]byte, in *[BlockBits]byte) {
	for i := range in {
		in[i] = block[i/8] >> (7 - i%8) & 1
	}
}
