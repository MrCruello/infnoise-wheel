package sp80090b

import (
	"errors"
	"math"
)

// DefaultClaim is the min-entropy per raw bit claimed for the Infinite Noise key.
// The circuit delivers about 0.86 in theory, but the compression estimator is
// pessimistic about its correlated bits and reports about 0.38 for a perfect
// model of it. The claim leaves some margin below that.
const DefaultClaim = 0.3

const (
	aptWindow      = 1024 // section 4.4.2, binary sources
	falseAlarmBits = 30   // false alarm probability of 2^-30 per test
)

// Errors reported by the continuous health tests.
var (
	ErrRepetition = errors.New("SP 800-90B repetition count test failed")
	ErrProportion = errors.New("SP 800-90B adaptive proportion test failed")
)

// Health runs the two continuous health tests of section 4.4 on raw bits.
type Health struct {
	runCutoff, windowCutoff int

	last  byte
	run   int
	ref   byte
	seen  int
	equal int
}

// NewHealth returns tests for a source claiming h bits of min-entropy per bit.
func NewHealth(h float64) *Health {
	return &Health{
		runCutoff:    1 + int(math.Ceil(falseAlarmBits/h)),
		windowCutoff: 1 + criticalBinomial(aptWindow, math.Exp2(-h), math.Exp2(-falseAlarmBits)),
		last:         2,
	}
}

// Add tests more raw bits, one per byte.
func (t *Health) Add(bits []byte) error {
	for _, b := range bits {
		if b == t.last {
			t.run++
		} else {
			t.last, t.run = b, 1
		}
		if t.run >= t.runCutoff {
			return ErrRepetition
		}
		if t.seen == 0 {
			t.ref, t.equal = b, 0
		}
		if b == t.ref {
			t.equal++
		}
		if t.equal >= t.windowCutoff {
			return ErrProportion
		}
		t.seen = (t.seen + 1) % aptWindow
	}
	return nil
}

// criticalBinomial returns the smallest k with P(X > k) <= alpha for
// X ~ Binomial(n, p).
func criticalBinomial(n int, p, alpha float64) int {
	ln, _ := math.Lgamma(float64(n + 1))
	tail := 0.0
	for k := n; k > 0; k-- {
		a, _ := math.Lgamma(float64(k + 1))
		b, _ := math.Lgamma(float64(n - k + 1))
		tail += math.Exp(ln - a - b + float64(k)*math.Log(p) + float64(n-k)*math.Log1p(-p))
		if tail > alpha {
			return k
		}
	}
	return 0
}
