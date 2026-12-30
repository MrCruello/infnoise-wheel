package sp80090b

import "math"

// tupleEstimates runs the t-tuple (6.3.5) and longest repeated substring (6.3.6)
// estimates. Both need, for every length t, how often t-bit strings repeat; that
// falls out of the longest-common-prefix (LCP) array of the sorted suffixes.
func tupleEstimates(s []byte) (tuple, lrs float64) {
	n := len(s)
	lcp := lcpArray(s)
	v := 0
	for _, l := range lcp {
		v = max(v, int(l))
	}

	// most[t] is the count of the most frequent t-tuple and pairs[t] the number
	// of pairs of equal t-tuples. A stack of LCP intervals visits each run of
	// suffixes sharing a prefix exactly once.
	most := make([]int, v+2)
	pairs := make([]float64, v+2)
	type interval struct{ length, start int }
	stack := []interval{{0, 0}}
	for i := 1; i <= n; i++ {
		l := 0
		if i < n {
			l = int(lcp[i])
		}
		start := i - 1
		for top := stack[len(stack)-1]; top.length > l; top = stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
			count := i - top.start
			below := max(l, stack[len(stack)-1].length)
			for t := top.length; t > below; t-- {
				most[t] = max(most[t], count)
				pairs[t] += float64(count) * float64(count-1) / 2
			}
			start = top.start
		}
		if stack[len(stack)-1].length < l {
			stack = append(stack, interval{l, start})
		}
	}

	u := 1
	for u <= v && most[u] >= 35 {
		u++
	}
	bound := func(p float64) float64 { return -math.Log2(upperBound(p, n)) }

	tuple = -1
	p := 0.0
	for t := 1; t < u; t++ {
		p = math.Max(p, math.Pow(float64(most[t])/float64(n-t+1), 1/float64(t)))
	}
	if p > 0 {
		tuple = bound(p)
	}

	lrs = -1
	if v >= u {
		p = 0
		for t := u; t <= v; t++ {
			m := float64(n - t + 1)
			p = math.Max(p, math.Pow(pairs[t]/(m*(m-1)/2), 1/float64(t)))
		}
		lrs = bound(p)
	}
	return tuple, lrs
}

// lcpArray returns, for each suffix in sorted order, the length of the prefix it
// shares with the suffix before it.
func lcpArray(s []byte) []int32 {
	n := len(s)
	sa, rank := suffixArray(s)
	lcp := make([]int32, n)
	h := 0
	for i := range n { // Kasai's algorithm
		if rank[i] == 0 {
			h = 0
			continue
		}
		j := int(sa[rank[i]-1])
		for i+h < n && j+h < n && s[i+h] == s[j+h] {
			h++
		}
		lcp[rank[i]] = int32(h)
		if h > 0 {
			h--
		}
	}
	return lcp
}

// suffixArray sorts the suffixes by prefix doubling, starting from 16-bit
// prefixes. It takes a few rounds on random data and stays O(n log n) on
// repetitive data.
func suffixArray(s []byte) (sa, rank []int32) {
	const first = 16
	n := len(s)
	sa, rank = make([]int32, n), make([]int32, n)
	tmp, next := make([]int32, n), make([]int32, n)

	// The key counts how many real bits it holds, so that a suffix sorts before
	// any longer suffix it is a prefix of.
	key := 0
	for i := n - 1; i >= 0; i-- {
		key = key>>1 | int(s[i])<<(first-1)
		rank[i] = int32(key*(first+1) + min(first, n-i))
	}
	count := make([]int32, max(n, (first+1)<<first+first)+2)
	sortBy := func(src, dst []int32, limit int) {
		c := count[:limit+1]
		clear(c)
		for _, i := range src {
			c[rank[i]+1]++
		}
		for k := 1; k <= limit; k++ {
			c[k] += c[k-1]
		}
		for _, i := range src {
			dst[c[rank[i]]] = i
			c[rank[i]]++
		}
	}
	for i := range tmp {
		tmp[i] = int32(i)
	}
	sortBy(tmp, sa, (first+1)<<first+first)

	second := func(i int32, k int) int32 {
		if int(i)+k < n {
			return rank[int(i)+k]
		}
		return -1
	}
	rerank := func(k int) int {
		next[sa[0]] = 0
		r := int32(0)
		for i := 1; i < n; i++ {
			a, b := sa[i-1], sa[i]
			if rank[a] != rank[b] || (k > 0 && second(a, k) != second(b, k)) {
				r++
			}
			next[b] = r
		}
		rank, next = next, rank
		return int(r) + 1
	}
	classes := rerank(0)
	for k := first; classes < n; k *= 2 {
		// Order by the second half, then a stable sort by the first half.
		p := 0
		for i := max(0, n-k); i < n; i++ {
			tmp[p] = int32(i)
			p++
		}
		for _, i := range sa {
			if int(i) >= k {
				tmp[p] = i - int32(k)
				p++
			}
		}
		sortBy(tmp, sa, classes)
		classes = rerank(k)
	}
	return sa, rank
}
