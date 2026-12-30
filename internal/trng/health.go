package trng

import (
	"errors"
	"math"
)

// The health check is a port of healthcheck.c from the Infinite Noise project
// (public domain, CC0). It learns how predictable each bit is from the previous
// 14 and compares the entropy it measures with what the circuit must deliver.
const (
	contextBits = 14
	designK     = 1.84 // gain of the noise multiplier
	accuracy    = 1.03 // accepted ratio between measured and expected entropy
	minData     = 80000
	maxRun      = 20
	maxCount    = 1 << 14
	comp1       = 1 // pins carrying the two comparator outputs
	comp2       = 4
)

var (
	expectedEntropy = math.Log2(designK)

	errRun       = errors.New("health check: more than 20 identical bits in a row")
	errOffTarget = errors.New("health check: measured entropy is outside the expected range")
)

type health struct {
	counts     [2][1 << contextBits][2]uint32
	prev       int
	run        int
	last       byte
	total      uint64
	sampled    int
	entropy    int
	prob       float64
	blockLevel int
	wasOK      bool
	offTarget  int // consecutive blocks with ok() false after the first success
}

func newHealth() *health { return &health{prob: 1, last: 2} }

// usedBit picks the comparator that settled at step i.
func usedBit(pins byte, i int) byte {
	if i&1 == 1 {
		return pins >> comp2 & 1
	}
	return pins >> comp1 & 1
}

// block extracts the raw bits of one exchange into raw and measures them.
func (h *health) block(in *[BlockBits]byte, raw []byte) error {
	h.blockLevel = 0
	for i, pins := range in {
		bit := usedBit(pins, i)
		raw[i] = bit
		if bit == h.last {
			h.run++
		} else {
			h.last, h.run = bit, 1
		}
		h.total++
		if h.run > maxRun && h.total > 100 {
			return errRun
		}
		c := &h.counts[i&1][h.prev]
		if c[bit] != 0 {
			h.prob *= float64(c[bit]) / float64(c[0]+c[1])
		}
		for h.prob <= 0.5 {
			h.prob *= 2
			h.entropy++
			h.blockLevel++
		}
		c[bit]++
		if c[bit] == maxCount {
			for p := range h.counts {
				for k := range h.counts[p] {
					h.counts[p][k][0] >>= 1
					h.counts[p][k][1] >>= 1
				}
			}
		}
		h.sampled++
		if h.sampled == minData {
			h.sampled >>= 1
			h.entropy >>= 1
		}
		h.prev = (h.prev<<1 | int(bit)) & (1<<contextBits - 1)
	}
	return nil
}

// resync restores the bit history after a block that was not measured.
func (h *health) resync(in *[BlockBits]byte) {
	for i := BlockBits - contextBits; i < BlockBits; i++ {
		h.prev = (h.prev<<1 | int(usedBit(in[i], i))) & (1<<contextBits - 1)
	}
	h.last, h.run = 2, 0
}

func (h *health) entropyPerBit() float64 {
	if h.sampled == 0 {
		return 0
	}
	return float64(h.entropy) / float64(h.sampled)
}

func (h *health) ok() bool {
	e := h.entropyPerBit()
	return h.total >= minData && e*accuracy >= expectedEntropy && e/accuracy <= expectedEntropy
}

func (h *health) blockOnTarget() bool {
	return math.Floor(BlockBits*expectedEntropy) < float64(h.blockLevel)*accuracy
}

// usableEntropy is the entropy credited to the last block: what was measured,
// capped by what the circuit can deliver.
func (h *health) usableEntropy() int {
	return min(h.blockLevel, int(BlockBits*expectedEntropy/accuracy))
}
