// Package sp80090b implements the non-IID min-entropy estimators of NIST
// SP 800-90B section 6.3 for binary sources, and the continuous health tests of
// section 4.4.
//
// The estimators follow NIST's public reference tool
// (https://github.com/usnistgov/SP800-90B_EntropyAssessment) and are checked
// against its output in the package tests. This is an independent
// implementation; it is not endorsed by NIST.
package sp80090b

import (
	"context"
	"errors"
	"math"
)

const zAlpha = 2.5758293035489008

// MinSamples is the smallest sample SP 800-90B accepts (section 3.1.1).
const MinSamples = 1_000_000

// Estimate is the result of one estimator, in bits of min-entropy per raw bit.
type Estimate struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// Assess runs the ten estimators over bits (one bit per byte, 0 or 1) and
// returns each result and the lowest one. progress may be nil.
func Assess(ctx context.Context, bits []byte, progress func(done, total int)) ([]Estimate, float64, error) {
	if len(bits) < MinSamples {
		return nil, 0, errors.New("sp80090b: at least 1,000,000 samples are required")
	}
	ones := 0
	for _, b := range bits {
		if b > 1 {
			return nil, 0, errors.New("sp80090b: samples must be 0 or 1")
		}
		ones += int(b)
	}
	if ones == 0 || ones == len(bits) {
		return nil, 0, errors.New("sp80090b: the source is stuck on one value")
	}

	var tuple, lrs float64
	steps := []struct {
		name string
		run  func() float64
	}{
		{"mcv", func() float64 { return mostCommonValue(bits) }},
		{"collision", func() float64 { return collision(bits) }},
		{"markov", func() float64 { return markov(bits) }},
		{"compression", func() float64 { return compression(bits) }},
		{"tuple", func() float64 { tuple, lrs = tupleEstimates(bits); return tuple }},
		{"lrs", func() float64 { return lrs }},
		{"multimcw", func() float64 { return multiMCW(bits) }},
		{"lag", func() float64 { return lagPrediction(bits) }},
		{"multimmc", func() float64 { return multiMMC(bits) }},
		{"lz78y", func() float64 { return lz78y(bits) }},
	}
	out := make([]Estimate, 0, len(steps))
	lowest := 1.0
	for i, s := range steps {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		v := s.run()
		if v < 0 || math.IsNaN(v) {
			return nil, 0, errors.New("sp80090b: the " + s.name + " estimator could not run on this sample")
		}
		out = append(out, Estimate{s.name, v})
		lowest = math.Min(lowest, v)
		if progress != nil {
			progress(i+1, len(steps))
		}
	}
	return out, lowest, nil
}

func upperBound(p float64, n int) float64 {
	return math.Min(1, p+zAlpha*math.Sqrt(p*(1-p)/float64(n-1)))
}

// Section 6.3.1.
func mostCommonValue(s []byte) float64 {
	ones := 0
	for _, b := range s {
		ones += int(b)
	}
	mode := max(ones, len(s)-ones)
	return -math.Log2(upperBound(float64(mode)/float64(len(s)), len(s)))
}

// Section 6.3.2, using the closed form for binary sources.
func collision(s []byte) float64 {
	i, v, sum := 0, 0, 0.0
	for i < len(s)-1 {
		t := 3
		if s[i] == s[i+1] {
			t = 2
		} else if i >= len(s)-2 {
			break
		}
		v++
		sum += float64(t * t)
		i += t
	}
	x := float64(i) / float64(v)
	sigma := math.Sqrt((sum - float64(i)*x) / float64(v-1))
	x = math.Max(2, x-zAlpha*sigma/math.Sqrt(float64(v)))
	if x >= 2.5 {
		return 1
	}
	return -math.Log2(0.5 + math.Sqrt(1.25-0.5*x))
}

// Section 6.3.3.
func markov(s []byte) float64 {
	var n [2]float64
	var t [2][2]float64
	for i := 0; i < len(s)-1; i++ {
		n[s[i]]++
		t[s[i]][s[i+1]]++
	}
	for a := range t {
		if n[a] > 0 {
			t[a][0] /= n[a]
			t[a][1] = 1 - t[a][0]
		}
	}
	n[s[len(s)-1]]++
	p0 := n[0] / float64(len(s))
	p1 := 1 - p0
	// -log2(0) is +Inf, so impossible sequences never become the minimum. The
	// weights are never zero, so 0*Inf cannot occur.
	l := func(p float64) float64 { return -math.Log2(p) }
	h := math.Min(128, l(p0)+127*l(t[0][0]))
	h = math.Min(h, l(p0)+64*l(t[0][1])+63*l(t[1][0]))
	h = math.Min(h, l(p0)+l(t[0][1])+126*l(t[1][1]))
	h = math.Min(h, l(p1)+l(t[1][0])+126*l(t[0][0]))
	h = math.Min(h, l(p1)+64*l(t[1][0])+63*l(t[0][1]))
	h = math.Min(h, l(p1)+127*l(t[1][1]))
	return math.Min(h/128, 1)
}

// Section 6.3.4, with 6-bit blocks and a 1000-block dictionary.
func compression(s []byte) float64 {
	const b, d, alphabet = 6, 1000, 64
	blocks := len(s) / b
	if blocks <= d+1 {
		return -1
	}
	log2 := make([]float64, blocks+1)
	for i := 1; i <= blocks; i++ {
		log2[i] = math.Log2(float64(i))
	}
	var dict [alphabet]int
	block := func(i int) int {
		v := 0
		for _, bit := range s[i*b : i*b+b] {
			v = v<<1 | int(bit)
		}
		return v
	}
	for i := 0; i < d; i++ {
		dict[block(i)] = i + 1
	}
	v := float64(blocks - d)
	var sum, sumSq kahan
	for i := d; i < blocks; i++ {
		w := block(i)
		l := log2[i+1-dict[w]]
		sum.add(l)
		sumSq.add(l * l)
		dict[w] = i + 1
	}
	x := sum.sum / v
	sigma := 0.5907 * math.Sqrt(sumSq.sum/(v-1)-x*x)
	x -= zAlpha * sigma / math.Sqrt(v)

	g := func(z float64) float64 {
		term := 1 - z
		bi := term
		var ai, first kahan
		for i := 2; i <= d; i++ {
			ai.add(log2[i] * bi)
			bi *= term
		}
		ad := ai.sum
		truncated := false
		for i := d + 1; i <= blocks-1; i++ {
			a := log2[i] * bi
			ai.add(a)
			scaled := float64(blocks-i) * a
			if scaled <= 0 {
				truncated = true
				break
			}
			first.add(scaled)
			bi *= term
		}
		first.add(v * ad)
		if !truncated {
			ai.add(log2[blocks] * bi)
		}
		return z * (z*first.sum + ai.sum - ad) / v
	}
	expected := func(p float64) float64 {
		return g(p) + (alphabet-1)*g((1-p)/(alphabet-1))
	}
	lo, hi := 1.0/alphabet, 1.0
	if expected(lo) <= x {
		return 1
	}
	// expected() decreases as p grows.
	p := bisect(lo, hi, func(p float64) bool { return expected(p) > x })
	return -math.Log2(p) / b
}

type kahan struct{ sum, comp float64 }

func (k *kahan) add(v float64) {
	y := v - k.comp
	t := k.sum + y
	k.comp = (t - k.sum) - y
	k.sum = t
}

// bisect narrows [lo, hi] while above(mid) says the solution is above mid.
func bisect(lo, hi float64, above func(float64) bool) float64 {
	for range 100 {
		mid := (lo + hi) / 2
		if mid <= lo || mid >= hi {
			break
		}
		if above(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// predictionEstimate turns a predictor's score into min-entropy (steps shared by
// sections 6.3.7 to 6.3.10).
func predictionEstimate(correct, n, maxRun int) float64 {
	p := float64(correct) / float64(n)
	global := 1 - math.Pow(0.01, 1/float64(n))
	if p > 0 {
		global = upperBound(p, n)
	}
	best := math.Max(0.5, global)
	if best < 1 {
		target := math.Log(0.99)
		above := func(p float64) bool { return logNoRun(p, maxRun+1, n) > target }
		if above(best) {
			best = bisect(best, 1, above)
		}
	}
	return -math.Log2(best)
}

// logNoRun is the log-probability of seeing no run of r correct predictions in n
// trials. It works on y = x-1 to stay accurate in double precision.
func logNoRun(p float64, r, n int) float64 {
	if p >= 1 {
		return math.Inf(-1)
	}
	q := 1 - p
	rf := float64(r)
	c := q * math.Pow(p, rf)
	y := 0.0
	for range 66 {
		next := c * math.Exp((rf+1)*math.Log1p(y))
		if next-y <= 1e-17*next {
			y = next
			break
		}
		y = next
	}
	return math.Log1p(-p*y/q) - math.Log1p(-rf*y) - (float64(n)+1)*math.Log1p(y)
}

// Section 6.3.7.
func multiMCW(s []byte) float64 {
	windows := [4]int{63, 255, 1023, 4095}
	if len(s) <= windows[3] {
		return -1
	}
	var counts, last [4][2]int
	var frequent [4]byte
	var top, score [4]int
	for i := 0; i < windows[3]; i++ {
		for j, w := range windows {
			if i < w {
				b := s[i]
				counts[j][b]++
				if top[j] <= counts[j][b] {
					top[j], frequent[j] = counts[j][b], b
				}
				last[j][b] = i
			}
		}
	}
	winner, correct, run, maxRun := 0, 0, 0, 0
	for i := windows[0]; i < len(s); i++ {
		b := s[i]
		if frequent[winner] == b {
			correct++
			run++
			maxRun = max(maxRun, run)
		} else {
			run = 0
		}
		for j, w := range windows {
			if i >= w && frequent[j] == b {
				score[j]++
				if score[j] >= score[winner] {
					winner = j
				}
			}
		}
		for j, w := range windows {
			if i < w {
				continue
			}
			old := s[i-w]
			counts[j][old]--
			counts[j][b]++
			last[j][b] = i
			if old != frequent[j] {
				if top[j] <= counts[j][b] {
					top[j], frequent[j] = counts[j][b], b
				}
				continue
			}
			top[j]--
			pos := i - w
			for k := range 2 {
				if top[j] < counts[j][k] || (top[j] == counts[j][k] && pos <= last[j][k]) {
					top[j], frequent[j], pos = counts[j][k], byte(k), last[j][k]
				}
			}
		}
	}
	return predictionEstimate(correct, len(s)-windows[0], maxRun)
}

// Section 6.3.8.
func lagPrediction(s []byte) float64 {
	const depth = 128
	var score [depth]int
	winner, high, correct, run, maxRun := 0, 0, 0, 0, 0
	for i := 1; i < len(s); i++ {
		b := s[i]
		if s[i-winner-1] == b {
			correct++
			run++
			maxRun = max(maxRun, run)
		} else {
			run = 0
		}
		for lag := 0; lag < min(depth, i); lag++ {
			if s[i-lag-1] == b {
				score[lag]++
				if score[lag] >= high {
					winner, high = lag, score[lag]
				}
			}
		}
	}
	return predictionEstimate(correct, len(s)-1, maxRun)
}

// Section 6.3.9.
func multiMMC(s []byte) float64 {
	const depth, maxEntries = 16, 100000
	var dict [depth][][2]int32
	var entries, score [depth]int
	for d := range dict {
		dict[d] = make([][2]int32, 1<<(d+1))
	}
	pattern := 0
	for d := range depth {
		pattern = pattern<<1 | int(s[d])
		dict[d][pattern][s[d+1]] = 1
		entries[d] = 1
	}
	winner, correct, run, maxRun := 0, 0, 0, 0
	for i := 2; i < len(s); i++ {
		b := s[i]
		current := winner
		pattern, found := 0, true
		for d := 0; d < depth && d <= i-2; d++ {
			pattern |= int(s[i-d-1]) << d
			e := &dict[d][pattern]
			if found {
				guess, count := byte(1), e[1]
				if e[0] > e[1] {
					guess, count = 0, e[0]
				}
				found = count != 0
				if found && guess == b {
					score[d]++
					if score[d] >= score[winner] {
						winner = d
					}
					if d == current {
						correct++
						run++
						maxRun = max(maxRun, run)
					}
				} else if found && d == current {
					run = 0
				}
			}
			if found && e[b] != 0 {
				e[b]++
			} else if entries[d] < maxEntries {
				e[b] = 1
				entries[d]++
			}
		}
	}
	return predictionEstimate(correct, len(s)-2, maxRun)
}

// Section 6.3.10.
func lz78y(s []byte) float64 {
	const depth, maxEntries = 16, 65536
	var dict [depth + 1][][2]int32
	for j := 1; j <= depth; j++ {
		dict[j] = make([][2]int32, 1<<j)
	}
	pattern := 0
	for j := 1; j <= depth; j++ {
		pattern |= int(s[depth-j]) << (j - 1)
		dict[j][pattern][s[depth]] = 1
	}
	entries := depth
	full := 0
	for _, b := range s[:depth] {
		full = full<<1 | int(b)
	}
	correct, run, maxRun := 0, 0, 0
	for i := depth + 1; i < len(s); i++ {
		b := s[i]
		full = (full<<1 | int(s[i-1])) & (1<<depth - 1)
		guess, best := byte(2), int32(0)
		for j := depth; j > 0; j-- {
			e := &dict[j][full&(1<<j-1)]
			g, count := byte(1), e[1]
			if e[0] > e[1] {
				g, count = 0, e[0]
			}
			if count > 0 {
				if count > best {
					best, guess = count, g
				}
				e[b]++
			} else if entries < maxEntries {
				e[b] = 1
				entries++
			}
		}
		if guess == b {
			correct++
			run++
			maxRun = max(maxRun, run)
		} else {
			run = 0
		}
	}
	return predictionEstimate(correct, len(s)-depth-1, maxRun)
}
