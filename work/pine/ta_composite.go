package pine

import (
	"math"
	"sort"
)

// The ta functions and series not already written in Pine in decl.go's prelude:
// the ones that need several series or a window of their own.
func taComposites() map[string]*bfn {
	m := map[string]*bfn{}

	// Intraday intensity: where the close sits in the bar's range, by volume.
	m["ta.iii"] = &bfn{params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
			return cx{}, err
		}
		rec, b := c.record(a[0])
		recH, bh := c.record(barX("high"))
		recL, bl := c.record(barX("low"))
		recV, bv := c.record(barX("volume"))
		return numX(func(m *Machine) float64 {
			rec(m)
			recH(m)
			recL(m)
			recV(m)
			n := length(a[1].f(m))
			s, h, l, v := win(m, b, n), win(m, bh, n), win(m, bl, n), win(m, bv, n)
			if s == nil || h == nil || l == nil || v == nil || anyNaN(h) || anyNaN(l) || anyNaN(v) {
				return nan
			}
			out := 0.0
			for i := range h {
				if h[i] == l[i] {
					continue
				}
				out += (2*s[i] - h[i] - l[i]) / (h[i] - l[i]) * v[i]
			}
			return out
		}), nil
	}}

	// Rank correlation: the bar order against the source's own order, ×100.
	m["ta.rci"] = rolling("", func(w []float64) float64 {
		if anyNaN(w) {
			return nan
		}
		n := len(w)
		if n < 2 {
			return nan
		}
		rank := make([]int, n)
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		sort.Slice(idx, func(a, b int) bool { return w[idx[a]] < w[idx[b]] })
		for r, i := range idx {
			rank[i] = r + 1
		}
		d := 0
		for i := 0; i < n; i++ {
			x := rank[i] - (i + 1)
			d += x * x
		}
		return 100 * (1 - 6*float64(d)/float64(n*(n*n-1)))
	})

	// Center of gravity: the newer a value in the window, the more it pulls.
	m["ta.cog"] = rolling("", func(w []float64) float64 {
		if anyNaN(w) {
			return nan
		}
		num, den := 0.0, 0.0
		for i, v := range w {
			num += float64(i+1) * v
			den += v
		}
		if den == 0 {
			return nan
		}
		return -num / den
	})

	// The window's most common value, the smallest of its equals.
	m["ta.mode"] = rolling("", func(w []float64) float64 {
		if anyNaN(w) {
			return nan
		}
		counts := map[float64]int{}
		best, bestN := w[0], 0
		for _, v := range w {
			counts[v]++
			if n := counts[v]; n > bestN || n == bestN && v < best {
				best, bestN = v, n
			}
		}
		return best
	})

	// The window's value at a percentage, 0–100, as TradingView's is.
	percentile := func(f func(s []float64, p float64) float64) *bfn {
		return &bfn{params: []string{"source", "length", "percentage"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length", "percentage"}, "source", "length"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			return numX(func(m *Machine) float64 {
				rec(m)
				w := win(m, b, length(a[1].f(m)))
				if w == nil || anyNaN(w) {
					return nan
				}
				return f(slicesSorted(w), a[2].f(m))
			}), nil
		}}
	}
	m["ta.percentile_nearest_rank"] = percentile(func(s []float64, p float64) float64 {
		k := 0
		switch {
		case p >= 100:
			k = len(s) - 1
		case p > 0:
			k = max(min(int(math.Ceil(p/100*float64(len(s))))-1, len(s)-1), 0)
		}
		return s[k]
	})
	m["ta.percentile_linear_interpolation"] = percentile(func(s []float64, p float64) float64 {
		f := max(min(p, 100), 0) / 100 * float64(len(s)-1)
		i := int(f)
		if i >= len(s)-1 {
			return s[len(s)-1]
		}
		return s[i] + (s[i+1]-s[i])*(f-float64(i))
	})

	return m
}

// accumulated is a series adding each bar's step to the one before's: pvt,
// wad and wvad are all running totals.
func accumulated(step func(m *Machine) float64) func(*compiler) cx {
	return func(c *compiler) cx {
		b := c.newBuf(false)
		v := numX(func(m *Machine) float64 {
			x := step(m)
			prev := 0.0
			if m.i > 0 && !math.IsNaN(m.buf[b][m.i-1]) {
				prev = m.buf[b][m.i-1]
			}
			if math.IsNaN(x) || m.i == 0 {
				m.buf[b][m.i] = nan
				if !math.IsNaN(x) && m.i == 0 {
					m.buf[b][m.i] = x // the first step has nothing before it
				}
				return m.buf[b][m.i]
			}
			m.buf[b][m.i] = prev + x
			return m.buf[b][m.i]
		})
		v.hist = func(m *Machine, k int) float64 {
			if k < 0 || k > m.i {
				return nan
			}
			return m.buf[b][m.i-k]
		}
		return v
	}
}

func taSeries() map[string]func(*compiler) cx {
	hi, lo, close, open := barX("high"), barX("low"), barX("close"), barX("open")
	vol := barX("volume")
	prevClose := func(m *Machine) float64 {
		if m.i == 0 {
			return nan
		}
		return m.bars[m.i-1].C
	}
	return map[string]func(*compiler) cx{
		// Intraday intensity index as TradingView defines it: a series
		// variable with no arguments, not a windowed function.
		"ta.iii": func(*compiler) cx {
			return numX(func(m *Machine) float64 {
				h, l := hi.f(m), lo.f(m)
				if math.IsNaN(h) || math.IsNaN(l) || h == l {
					return nan
				}
				return (2*close.f(m) - h - l) / (h - l) * vol.f(m)
			})
		},
		// Price volume trend: the change, weighted by the volume.
		"ta.pvt": accumulated(func(m *Machine) float64 {
			pc := prevClose(m)
			if math.IsNaN(pc) || pc == 0 {
				return nan
			}
			return (close.f(m) - pc) / pc * vol.f(m)
		}),
		// Williams accumulation: the close's gain or loss from the bar's range.
		"ta.wad": accumulated(func(m *Machine) float64 {
			pc := prevClose(m)
			if math.IsNaN(pc) {
				return nan
			}
			c := close.f(m)
			if c > pc {
				return c - math.Min(lo.f(m), pc)
			}
			return c - math.Max(hi.f(m), pc)
		}),
		// Williams variable accumulation: the body's share of the range, by volume.
		"ta.wvad": accumulated(func(m *Machine) float64 {
			h, l := hi.f(m), lo.f(m)
			if h == l || math.IsNaN(h) || math.IsNaN(l) {
				return nan
			}
			return (close.f(m) - open.f(m)) / (h - l) * vol.f(m)
		}),
	}
}

// slicesSorted is the window sorted, a copy: the window itself stays.
func slicesSorted(w []float64) []float64 {
	s := append([]float64(nil), w...)
	sort.Float64s(s)
	return s
}

func init() {
	for name, f := range taComposites() {
		builtinFuncs[name] = f
	}
	for name, f := range taSeries() {
		builtinVars[name] = f
	}
}
