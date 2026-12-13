package pine

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"candle/lang"
)

// bfn is a built-in function: its parameters by name, in order, and how a
// call of it compiles.
type bfn struct {
	params  []string
	pure    bool // the same arguments give the same value: constant for constants
	global  bool // only at the top level of the script
	compile func(c *compiler, a []cx, x *callX) (cx, error)
}

var nan = math.NaN()

func given(a cx) bool { return a.k != kMissing }

// need checks that the arguments named are given, and are numbers.
func need(x *callX, a []cx, params []string, names ...string) error {
	for _, n := range names {
		i := slices.Index(params, n)
		if i < 0 || i >= len(a) || !given(a[i]) {
			return errAt(x.t, "%s 少了参数 %s", x.fn, n)
		}
		if a[i].k != kFloat {
			return errAt(a[i].tok, "%s 的参数 %s 要是数值", x.fn, n)
		}
	}
	return nil
}

// or is a, or def when not given.
func or(a cx, def float64) cx {
	if !given(a) {
		return konstX(def)
	}
	return a
}

func length(v float64) int {
	if math.IsNaN(v) {
		return 0
	}
	return int(math.Round(v))
}

// record keeps v's values by bar in a buffer of its own.
func (c *compiler) record(v cx) (func(m *Machine) float64, int) {
	b := c.newBuf(false)
	return func(m *Machine) float64 {
		x := v.f(m)
		m.buf[b][m.i] = x
		return x
	}, b
}

// win is the last n values of buffer b up to the bar, nil while fewer.
func win(m *Machine, b, n int) []float64 {
	if n < 1 || m.i < n-1 {
		return nil
	}
	return m.buf[b][m.i-n+1 : m.i+1]
}

func past(m *Machine, b, k int) float64 {
	if k < 0 || k > m.i {
		return nan
	}
	return m.buf[b][m.i-k]
}

// inBlock is the source's own past when the call may not run on every bar: in
// an if, a switch or a loop a buffer it kept would have holes. c.depth counts
// the functions among c.local, so a function's body run straight through is
// not a block.
func (c *compiler) inBlock(src cx) func(m *Machine, k int) float64 {
	if c.local > c.depth && src.hist != nil {
		return src.hist
	}
	return nil
}

// window is the last n values of a buffer, its holes filled from the source's
// own past: a call that runs only on some bars leaves the bars it did not run
// on empty, and those are read as the source had them.
func window(m *Machine, hist func(m *Machine, k int) float64, b, n int) []float64 {
	w := win(m, b, n)
	if w == nil || hist == nil {
		return w
	}
	holes := false
	for _, v := range w {
		if math.IsNaN(v) {
			holes = true
			break
		}
	}
	if !holes {
		return w
	}
	w = slices.Clone(w)
	for k := range w {
		if j := len(w) - 1 - k; math.IsNaN(w[j]) {
			w[j] = hist(m, k)
		}
	}
	return w
}

// pastAt is the last n values up to bar at, read from a source's own past.
func pastAt(m *Machine, hist func(m *Machine, k int) float64, at, n int) []float64 {
	if n < 1 || at < n-1 || at > m.i {
		return nil
	}
	w := make([]float64, n)
	for k := range w {
		w[n-1-k] = hist(m, m.i-at+k)
	}
	return w
}

// presentWindow is the last n values of a call's buffer that exist, oldest
// first: a hole, whether the source was na or the call did not run on that
// bar, is walked past so the window reaches further back. nil while fewer
// than n exist.
func presentWindow(m *Machine, hist func(m *Machine, k int) float64, b, n int) []float64 {
	return presentWindowAt(m, hist, b, m.i, n)
}

// presentWindowAt is presentWindow ending at bar at. A window with no hole,
// the usual one, is the buffer itself and costs no copy.
func presentWindowAt(m *Machine, hist func(m *Machine, k int) float64, b, at, n int) []float64 {
	if n < 1 {
		return nil
	}
	if at >= n-1 {
		if w := m.buf[b][at-n+1 : at+1]; !anyNaN(w) {
			return w
		}
	}
	w := make([]float64, 0, n)
	for k := at; k >= 0 && len(w) < n; k-- {
		x := m.buf[b][k]
		if math.IsNaN(x) && hist != nil {
			x = hist(m, m.i-k)
		}
		if !math.IsNaN(x) {
			w = append(w, x)
		}
	}
	if len(w) < n {
		return nil
	}
	slices.Reverse(w)
	return w
}

// presentPast is presentWindowAt from a source's own past alone, for a call
// that has no buffer of its own on the bars it skipped.
func presentPast(m *Machine, hist func(m *Machine, k int) float64, at, n int) []float64 {
	if n < 1 {
		return nil
	}
	w := make([]float64, 0, n)
	for k := at; k >= 0 && len(w) < n; k-- {
		if x := hist(m, m.i-k); !math.IsNaN(x) {
			w = append(w, x)
		}
	}
	if len(w) < n {
		return nil
	}
	slices.Reverse(w)
	return w
}

// windowExtreme is the highest (sign 1) or lowest (sign -1) of the last n
// values that exist from bar n-1 on, or as many as there are, and how many
// chart bars back it is; na when the call has run on fewer than n bars.
func windowExtreme(m *Machine, hist func(m *Machine, k int) float64, b, n int, sign float64) (float64, float64) {
	if n < 1 || m.i < n-1 {
		return nan, nan
	}
	best, at, found := nan, nan, 0
	for k := m.i; k >= 0 && found < n; k-- {
		x := m.buf[b][k]
		if math.IsNaN(x) && hist != nil {
			x = hist(m, m.i-k)
		}
		if math.IsNaN(x) {
			continue
		}
		found++
		if math.IsNaN(best) || (x-best)*sign > 0 {
			best, at = x, float64(k-m.i)
		}
	}
	return best, at
}

// rolling is a function of a source's last length values: f is given
// them, oldest first, and none while there are fewer. One argument is the
// length, the source then def ("high" for ta.highest).
func rolling(def string, f func(w []float64) float64) *bfn {
	params := []string{"source", "length"}
	return &bfn{params: params, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		src, ln := a[0], a[1]
		if def != "" && !given(ln) {
			src, ln = barX(def), a[0]
		}
		if !given(src) || !given(ln) {
			return cx{}, errAt(x.t, "%s 少了参数", x.fn)
		}
		// In an if, a switch or a loop the call may not run on every bar, and
		// the window it kept has holes: they are read from the source's past.
		hist := c.inBlock(src)
		rec, b := c.record(src)
		return numX(func(m *Machine) float64 {
			rec(m)
			w := window(m, hist, b, length(ln.f(m)))
			if w == nil {
				return nan
			}
			return f(w)
		}), nil
	}}
}

func anyNaN(w []float64) bool {
	for _, v := range w {
		if math.IsNaN(v) {
			return true
		}
	}
	return false
}

// rollingPresent is rolling over the last length values that exist, as
// TradingView's ta.sma, ta.stdev, ta.median and math.sum read their window.
func rollingPresent(def string, f func(w []float64) float64) *bfn {
	params := []string{"source", "length"}
	return &bfn{params: params, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		src, ln := a[0], a[1]
		if def != "" && !given(ln) {
			src, ln = barX(def), a[0]
		}
		if !given(src) || !given(ln) {
			return cx{}, errAt(x.t, "%s 少了参数", x.fn)
		}
		hist := c.inBlock(src)
		rec, b := c.record(src)
		return numX(func(m *Machine) float64 {
			rec(m)
			w := presentWindow(m, hist, b, length(ln.f(m)))
			if w == nil {
				return nan
			}
			return f(w)
		}), nil
	}}
}

// rollingExtreme is ta.highest and its family: the last length values that
// exist from bar length-1 on, or as many as there are, and for the bars
// forms how many chart bars back the extreme is.
func rollingExtreme(def string, sign float64, bars bool) *bfn {
	params := []string{"source", "length"}
	return &bfn{params: params, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		src, ln := a[0], a[1]
		if def != "" && !given(ln) {
			src, ln = barX(def), a[0]
		}
		if !given(src) || !given(ln) {
			return cx{}, errAt(x.t, "%s 少了参数", x.fn)
		}
		hist := c.inBlock(src)
		rec, b := c.record(src)
		return numX(func(m *Machine) float64 {
			rec(m)
			best, at := windowExtreme(m, hist, b, length(ln.f(m)), sign)
			if bars {
				return at
			}
			return best
		}), nil
	}}
}

func mean(w []float64) float64 {
	s := 0.0
	for _, v := range w {
		s += v
	}
	return s / float64(len(w))
}

func wmaOf(w []float64) float64 {
	n := len(w)
	s, norm := 0.0, 0.0
	for j, v := range w {
		wt := float64(j + 1)
		s += v * wt
		norm += wt
	}
	_ = n
	return s / norm
}

// smoothing is ta.ema (alpha 2/(n+1)) or ta.rma (1/n): seeded with the SMA
// of the first n values, then each value weighed in by alpha.
func smoothing(alpha func(n int) float64) *bfn {
	return &bfn{params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
			return cx{}, err
		}
		return c.smooth(a[0], a[1], alpha), nil
	}}
}

func emaAlpha(n int) float64 { return 2 / float64(n+1) }
func rmaAlpha(n int) float64 { return 1 / float64(n) }

func (c *compiler) smooth(src, ln cx, alpha func(n int) float64) cx {
	hist := c.inBlock(src)
	st := c.newBuf(false)
	if hist != nil {
		// In an if, a switch or a loop the call runs on some bars only: the
		// bars it skipped are worked out from the source's own past, once,
		// and the newest bar then costs no more than one step. A source that
		// is na gives na but leaves the average where it was.
		return numX(func(m *Machine) float64 {
			s := m.buf[st]
			j := m.i
			for j > 0 && math.IsNaN(s[j-1]) { // back to the last bar worked out
				j--
			}
			n := length(ln.f(m))
			for k := j; k <= m.i; k++ {
				v := hist(m, m.i-k)
				prev := nan
				if k > 0 {
					prev = s[k-1]
				}
				switch {
				case math.IsNaN(v):
					s[k] = prev
				case !math.IsNaN(prev) && n >= 1:
					al := alpha(n)
					s[k] = al*v + (1-al)*prev
				default:
					if w := presentPast(m, hist, k, n); w != nil {
						s[k] = mean(w)
					} else {
						s[k] = nan
					}
				}
			}
			if math.IsNaN(hist(m, 0)) {
				return nan
			}
			return s[m.i]
		})
	}
	rec, b := c.record(src)
	return numX(func(m *Machine) float64 {
		v := rec(m)
		n := length(ln.f(m))
		s := m.buf[st]
		prev := nan
		if m.i > 0 {
			prev = s[m.i-1]
		}
		if math.IsNaN(v) {
			s[m.i] = prev
			return nan
		}
		switch {
		case !math.IsNaN(prev) && n >= 1:
			al := alpha(n)
			s[m.i] = al*v + (1-al)*prev
		default:
			if w := presentWindow(m, hist, b, n); w != nil {
				s[m.i] = mean(w)
			} else {
				s[m.i] = nan
			}
		}
		return s[m.i]
	})
}

// prevPresent is the last value that exists at or before bar from.
func prevPresent(m *Machine, hist func(m *Machine, k int) float64, b, from int) float64 {
	for k := from; k >= 0; k-- {
		x := m.buf[b][k]
		if math.IsNaN(x) && hist != nil {
			x = hist(m, m.i-k)
		}
		if !math.IsNaN(x) {
			return x
		}
	}
	return nan
}

// wma is ta.wma: na until length chart bars have passed, then the window
// holds the last value before a hole in its slot.
func (c *compiler) wma(src, ln cx) cx {
	hist := c.inBlock(src)
	rec, b := c.record(src)
	return numX(func(m *Machine) float64 {
		rec(m)
		n := length(ln.f(m))
		if m.i < n-1 {
			return nan
		}
		w := window(m, hist, b, n)
		if w == nil {
			return nan
		}
		w = slices.Clone(w)
		fill := prevPresent(m, hist, b, m.i-n)
		for j := range w {
			if math.IsNaN(w[j]) {
				w[j] = fill
			} else {
				fill = w[j]
			}
		}
		if anyNaN(w) {
			return nan
		}
		return wmaOf(w)
	})
}

func (c *compiler) sma(src, ln cx) cx {
	hist := c.inBlock(src)
	rec, b := c.record(src)
	return numX(func(m *Machine) float64 {
		rec(m)
		w := window(m, hist, b, length(ln.f(m)))
		if w == nil || anyNaN(w) {
			return nan
		}
		return mean(w)
	})
}

func barX(key string) cx {
	v := numX(func(m *Machine) float64 { return m.source(key) })
	v.hist = func(m *Machine, k int) float64 {
		if k > m.i {
			return nan
		}
		return sourceOf(m.bars[m.i-k], key)
	}
	v.source = key
	return v
}

// trX is the true range; na on the first bar unless handleNa, then high - low.
func trX(handleNa bool) cx {
	v := numX(func(m *Machine) float64 { return trueRange(m, handleNa) })
	v.hist = func(m *Machine, k int) float64 {
		if k < 0 || k > m.i {
			return nan
		}
		j := m.i - k
		if j == 0 {
			if handleNa {
				return m.bars[0].H - m.bars[0].L
			}
			return nan
		}
		b, pc := m.bars[j], m.bars[j-1].C
		return math.Max(b.H-b.L, math.Max(math.Abs(b.H-pc), math.Abs(b.L-pc)))
	}
	return v
}

func trueRange(m *Machine, handleNa bool) float64 {
	b := m.bars[m.i]
	if m.i == 0 {
		if handleNa {
			return b.H - b.L
		}
		return nan
	}
	pc := m.bars[m.i-1].C
	return math.Max(b.H-b.L, math.Max(math.Abs(b.H-pc), math.Abs(b.L-pc)))
}

func pure(params []string, f func(a []cx) func(m *Machine) float64) *bfn {
	return &bfn{params: params, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if len(params) > 0 && !strings.HasSuffix(params[0], "…") && (len(a) == 0 || !given(a[0])) {
			return cx{}, errAt(x.t, "%s 少了参数 %s", x.fn, params[0])
		}
		for i, v := range a {
			if given(v) && v.k != kFloat {
				return cx{}, errAt(v.tok, "%s 的参数 %s 要是数值", x.fn, params[min(i, len(params)-1)])
			}
		}
		return numX(f(a)), nil
	}}
}

func math1(fn func(float64) float64) *bfn {
	return pure([]string{"number"}, func(a []cx) func(m *Machine) float64 {
		return func(m *Machine) float64 { return fn(a[0].f(m)) }
	})
}

// fold folds the numbers given, as math.max does: na when one is.
func fold(fn func(a, b float64) float64, avg bool) *bfn {
	return &bfn{params: []string{"number0", "number1", "number…"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		var xs []cx
		for _, v := range a {
			if given(v) {
				if v.k != kFloat {
					return cx{}, errAt(v.tok, "%s 的参数要是数值", x.fn)
				}
				xs = append(xs, v)
			}
		}
		if len(xs) < 2 {
			return cx{}, errAt(x.t, "%s 至少要两个数", x.fn)
		}
		return numX(func(m *Machine) float64 {
			r := xs[0].f(m)
			for _, v := range xs[1:] {
				y := v.f(m)
				if math.IsNaN(r) || math.IsNaN(y) {
					return nan
				}
				r = fn(r, y)
			}
			if avg {
				return r / float64(len(xs))
			}
			return r
		}), nil
	}}
}

var builtinFuncs map[string]*bfn

var v4Inputs = map[string]string{"study": "indicator", "iff": "iff", "security": "request.security"}

func init() {
	builtinFuncs = map[string]*bfn{
		"na": pure([]string{"x"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 { return boolF(math.IsNaN(a[0].f(m))) }
		}),
		"nz": pure([]string{"source", "replacement"}, func(a []cx) func(m *Machine) float64 {
			r := or(a[1], 0)
			return func(m *Machine) float64 {
				if v := a[0].f(m); !math.IsNaN(v) {
					return v
				}
				return r.f(m)
			}
		}),
		"iff": pure([]string{"condition", "then", "_else"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 {
				if truth(a[0].f(m)) {
					return a[1].f(m)
				}
				return a[2].f(m)
			}
		}),
		"int": pure([]string{"x"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 { return math.Trunc(a[0].f(m)) }
		}),
		"float": pure([]string{"x"}, func(a []cx) func(m *Machine) float64 { return a[0].f }),
		"color": pure([]string{"x"}, func(a []cx) func(m *Machine) float64 { return a[0].f }),
		"bool": pure([]string{"x"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 { return boolF(truth(a[0].f(m))) }
		}),
		"fixnan": {params: []string{"source"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source"}, "source"); err != nil {
				return cx{}, err
			}
			o := c.newBuf(false)
			return numX(func(m *Machine) float64 {
				v := a[0].f(m)
				if math.IsNaN(v) && m.i > 0 {
					v = m.buf[o][m.i-1]
				}
				m.buf[o][m.i] = v
				return v
			}), nil
		}},

		"math.abs":       math1(math.Abs),
		"math.acos":      math1(math.Acos),
		"math.asin":      math1(math.Asin),
		"math.atan":      math1(math.Atan),
		"math.ceil":      math1(math.Ceil),
		"math.cos":       math1(math.Cos),
		"math.exp":       math1(math.Exp),
		"math.floor":     math1(math.Floor),
		"math.log":       math1(math.Log),
		"math.log10":     math1(math.Log10),
		"math.sin":       math1(math.Sin),
		"math.sqrt":      math1(math.Sqrt),
		"math.tan":       math1(math.Tan),
		"math.todegrees": math1(func(v float64) float64 { return v * 180 / math.Pi }),
		"math.toradians": math1(func(v float64) float64 { return v * math.Pi / 180 }),
		"math.sign": math1(func(v float64) float64 {
			switch {
			case v > 0:
				return 1
			case v < 0:
				return -1
			}
			return v
		}),
		"math.random": {params: []string{"min", "max"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) && !given(a[1]) {
				return numX(func(m *Machine) float64 { return m.rand.Float64() }), nil
			}
			if !given(a[0]) || !given(a[1]) {
				return cx{}, errAt(x.t, "math.random 要么不给参数，要么给最小值和最大值")
			}
			return numX(func(m *Machine) float64 {
				lo, hi := math.Round(a[0].f(m)), math.Round(a[1].f(m))
				if math.IsNaN(lo) || math.IsNaN(hi) {
					return nan
				}
				if hi < lo {
					lo, hi = hi, lo
				}
				return lo + math.Floor(m.rand.Float64()*(hi-lo+1))
			}), nil
		}},
		"math.pow": pure([]string{"base", "exponent"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 { return math.Pow(a[0].f(m), a[1].f(m)) }
		}),
		"math.round": pure([]string{"number", "precision"}, func(a []cx) func(m *Machine) float64 {
			if !given(a[1]) {
				return func(m *Machine) float64 { return roundHalfUp(a[0].f(m)) }
			}
			return func(m *Machine) float64 {
				p := math.Pow(10, math.Round(a[1].f(m)))
				return roundHalfUp(a[0].f(m)*p) / p
			}
		}),
		"math.round_to_mintick": {params: []string{"number"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return numX(func(m *Machine) float64 {
				t := m.tick()
				return roundHalfUp(a[0].f(m)/t) * t
			}), nil
		}},
		"math.max": fold(math.Max, false),
		"math.min": fold(math.Min, false),
		"math.avg": fold(func(a, b float64) float64 { return a + b }, true),
		"math.sum": rollingPresent("", func(w []float64) float64 {
			s := 0.0
			for _, v := range w {
				s += v
			}
			return s
		}),

		"ta.sma": rollingPresent("", mean),
		"ta.ema": smoothing(emaAlpha),
		"ta.rma": smoothing(rmaAlpha),
		"ta.wma": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			return c.wma(a[0], a[1]), nil
		}},
		"ta.stdev": {params: []string{"source", "length", "biased"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.deviation(a, x, true)
		}},
		"ta.variance": {params: []string{"source", "length", "biased"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.deviation(a, x, false)
		}},
		"ta.dev": rolling("", func(w []float64) float64 {
			if anyNaN(w) {
				return nan
			}
			mu := mean(w)
			s := 0.0
			for _, v := range w {
				s += math.Abs(v - mu)
			}
			return s / float64(len(w))
		}),
		"ta.median": rollingPresent("", func(w []float64) float64 {
			s := slices.Clone(w)
			sort.Float64s(s)
			if len(s)%2 == 1 {
				return s[len(s)/2]
			}
			return (s[len(s)/2-1] + s[len(s)/2]) / 2
		}),
		"ta.highest":     rollingExtreme("high", 1, false),
		"ta.lowest":      rollingExtreme("low", -1, false),
		"ta.highestbars": rollingExtreme("high", 1, true),
		"ta.lowestbars":  rollingExtreme("low", -1, true),
		"ta.range": rollingPresent("", func(w []float64) float64 {
			return extreme(w, 1) - extreme(w, -1)
		}),
		"ta.percentrank": rolling("", func(w []float64) float64 {
			cur := w[len(w)-1]
			if math.IsNaN(cur) {
				return 0
			}
			k := 0
			for _, v := range w[:len(w)-1] {
				if v <= cur {
					k++
				}
			}
			return 100 * float64(k) / float64(len(w)-1)
		}),
		"ta.vwma": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			src := a[0]
			pv := c.sma(numX(func(m *Machine) float64 { return src.f(m) * m.bars[m.i].V }), a[1])
			v := c.sma(numX(func(m *Machine) float64 { return m.bars[m.i].V }), a[1])
			return numX(func(m *Machine) float64 {
				p, q := pv.f(m), v.f(m)
				if q == 0 {
					return nan
				}
				return p / q
			}), nil
		}},
		"ta.hma": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			ln := a[1]
			half := c.wma(a[0], numX(func(m *Machine) float64 { return math.Floor(ln.f(m) / 2) }))
			full := c.wma(a[0], ln)
			diff := numX(func(m *Machine) float64 { return 2*half.f(m) - full.f(m) })
			return c.wma(diff, numX(func(m *Machine) float64 { return math.Round(math.Sqrt(ln.f(m))) })), nil
		}},
		"ta.alma": {params: []string{"series", "length", "offset", "sigma", "floor"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"series", "length", "offset", "sigma"}, "series", "length", "offset", "sigma"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			fl := or(a[4], 0)
			return numX(func(m *Machine) float64 {
				rec(m)
				n := length(a[1].f(m))
				w := win(m, b, n)
				if w == nil || anyNaN(w) {
					return nan
				}
				off, sigma := a[2].f(m), a[3].f(m)
				mm := off * float64(n-1)
				if truth(fl.f(m)) {
					mm = math.Floor(mm)
				}
				s := float64(n) / sigma
				norm, sum := 0.0, 0.0
				for i := 0; i < n; i++ {
					wt := math.Exp(-((float64(i) - mm) * (float64(i) - mm)) / (2 * s * s))
					norm += wt
					sum += w[i] * wt
				}
				return sum / norm
			}), nil
		}},
		"ta.swma": {params: []string{"source"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source"}, "source"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			return numX(func(m *Machine) float64 {
				rec(m)
				w := win(m, b, 4)
				if w == nil {
					return nan
				}
				return w[0]/6 + w[1]*2/6 + w[2]*2/6 + w[3]/6
			}), nil
		}},
		"ta.linreg": {params: []string{"source", "length", "offset"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			off := or(a[2], 0)
			return numX(func(m *Machine) float64 {
				rec(m)
				n := length(a[1].f(m))
				w := win(m, b, n)
				if w == nil || anyNaN(w) {
					return nan
				}
				var sx, sy, sxx, sxy float64
				for j, v := range w {
					fx := float64(j)
					sx, sy, sxx, sxy = sx+fx, sy+v, sxx+fx*fx, sxy+fx*v
				}
				fn := float64(n)
				d := fn*sxx - sx*sx
				slope := 0.0
				if d != 0 {
					slope = (fn*sxy - sx*sy) / d
				}
				intercept := (sy - slope*sx) / fn
				return intercept + slope*(fn-1-off.f(m))
			}), nil
		}},
		"ta.correlation": {params: []string{"source1", "source2", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source1", "source2", "length"}, "source1", "source2", "length"); err != nil {
				return cx{}, err
			}
			sx, sy := a[0], a[1]
			// TradingView's reference writes it out of five moving averages,
			// each over its own last values that exist.
			rx, bx := c.record(sx)
			ry, by := c.record(sy)
			rxy, bxy := c.record(numX(func(m *Machine) float64 { return sx.f(m) * sy.f(m) }))
			rxx, bxx := c.record(numX(func(m *Machine) float64 { return sx.f(m) * sx.f(m) }))
			ryy, byy := c.record(numX(func(m *Machine) float64 { return sy.f(m) * sy.f(m) }))
			return numX(func(m *Machine) float64 {
				rx(m)
				ry(m)
				rxy(m)
				rxx(m)
				ryy(m)
				n := length(a[2].f(m))
				wx, wy := presentWindow(m, nil, bx, n), presentWindow(m, nil, by, n)
				wxy, wxx, wyy := presentWindow(m, nil, bxy, n), presentWindow(m, nil, bxx, n), presentWindow(m, nil, byy, n)
				if wx == nil || wy == nil || wxy == nil || wxx == nil || wyy == nil {
					return nan
				}
				mx, my := mean(wx), mean(wy)
				ex := mean(wxx) - mx*mx
				ey := mean(wyy) - my*my
				if ex <= 0 || ey <= 0 {
					return nan
				}
				return (mean(wxy) - mx*my) / math.Sqrt(ex*ey)
			}), nil
		}},
		"ta.change": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.change(a, x, func(v, old float64) float64 { return v - old })
		}},
		"ta.mom": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			return c.change(a, x, func(v, old float64) float64 { return v - old })
		}},
		"ta.roc": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			return c.change(a, x, func(v, old float64) float64 {
				if old == 0 {
					return nan
				}
				return 100 * (v - old) / old
			})
		}},
		"ta.rsi": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			up := numX(func(m *Machine) float64 { return math.Max(rec(m)-past(m, b, 1), 0) })
			down := numX(func(m *Machine) float64 { return -math.Min(m.buf[b][m.i]-past(m, b, 1), 0) })
			if h := a[0].hist; h != nil { // the past the smoothing reads when the call runs in an if
				up.hist = func(m *Machine, k int) float64 { return math.Max(h(m, k)-h(m, k+1), 0) }
				down.hist = func(m *Machine, k int) float64 { return -math.Min(h(m, k)-h(m, k+1), 0) }
			}
			up = c.smooth(up, a[1], rmaAlpha)
			down = c.smooth(down, a[1], rmaAlpha)
			return numX(func(m *Machine) float64 {
				u := up.f(m)
				d := down.f(m)
				switch {
				case math.IsNaN(u) || math.IsNaN(d):
					return nan
				case d == 0:
					return 100
				case u == 0:
					return 0
				}
				return 100 - 100/(1+u/d)
			}), nil
		}},
		"ta.tr": {params: []string{"handle_na"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			h := or(a[0], 0)
			if h.konst { // a constant handle_na, as scripts write it
				return trX(truth(h.kv)), nil
			}
			v := numX(func(m *Machine) float64 { return trueRange(m, truth(h.f(m))) })
			v.hist = func(m *Machine, k int) float64 {
				if k < 0 || k > m.i {
					return nan
				}
				j := m.i - k
				if j == 0 {
					if truth(h.f(m)) {
						return m.bars[0].H - m.bars[0].L
					}
					return nan
				}
				b, pc := m.bars[j], m.bars[j-1].C
				return math.Max(b.H-b.L, math.Max(math.Abs(b.H-pc), math.Abs(b.L-pc)))
			}
			return v, nil
		}},
		"ta.atr": {params: []string{"length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"length"}, "length"); err != nil {
				return cx{}, err
			}
			return c.smooth(trX(true), a[0], rmaAlpha), nil
		}},
		"ta.cum": {params: []string{"source"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source"}, "source"); err != nil {
				return cx{}, err
			}
			return c.cum(a[0]), nil
		}},
		"ta.max": {params: []string{"source"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.allTime(a[0], math.Max), nil
		}},
		"ta.min": {params: []string{"source"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.allTime(a[0], math.Min), nil
		}},
		"ta.cross": {params: []string{"source1", "source2"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.cross(a, x, func(p, q float64) bool { return p > 0 && q <= 0 || p < 0 && q >= 0 })
		}},
		"ta.crossover": {params: []string{"source1", "source2"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.cross(a, x, func(p, q float64) bool { return p > 0 && q <= 0 })
		}},
		"ta.crossunder": {params: []string{"source1", "source2"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.cross(a, x, func(p, q float64) bool { return p < 0 && q >= 0 })
		}},
		"ta.rising": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.trend(a, x, 1)
		}},
		"ta.falling": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.trend(a, x, -1)
		}},
		"ta.barssince": {params: []string{"condition"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"condition"}, "condition"); err != nil {
				return cx{}, err
			}
			last := c.newBuf(false)
			return numX(func(m *Machine) float64 {
				at := nan
				if m.i > 0 {
					at = m.buf[last][m.i-1]
				}
				if truth(a[0].f(m)) {
					at = float64(m.i)
				}
				m.buf[last][m.i] = at
				return float64(m.i) - at
			}), nil
		}},
		"ta.valuewhen": {params: []string{"condition", "source", "occurrence"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"condition", "source"}, "condition", "source"); err != nil {
				return cx{}, err
			}
			rc, bc := c.record(a[0])
			rs, bs := c.record(a[1])
			occ := or(a[2], 0)
			return numX(func(m *Machine) float64 {
				rc(m)
				rs(m)
				k := length(occ.f(m))
				for j := m.i; j >= 0; j-- {
					if truth(m.buf[bc][j]) {
						if k == 0 {
							return m.buf[bs][j]
						}
						k--
					}
				}
				return nan
			}), nil
		}},
		"ta.pivot_point_levels": {params: []string{"type", "anchor", "developing"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.pivotPointLevels(a, x)
		}},
		"ta.pivothigh": {params: []string{"source", "leftbars", "rightbars"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.pivot(a, x, "high", 1)
		}},
		"ta.pivotlow": {params: []string{"source", "leftbars", "rightbars"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return c.pivot(a, x, "low", -1)
		}},
		"ta.macd": {params: []string{"source", "fastlen", "slowlen", "siglen"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "fastlen", "slowlen", "siglen"}, "source", "fastlen", "slowlen", "siglen"); err != nil {
				return cx{}, err
			}
			fast, slow := c.smooth(a[0], a[1], emaAlpha), c.smooth(a[0], a[2], emaAlpha)
			db := c.newBuf(false)
			dif := numX(func(m *Machine) float64 { return m.buf[db][m.i] })
			sig := c.smooth(dif, a[3], emaAlpha)
			return cx{k: kTuple, n: 3, tu: func(m *Machine) []float64 {
				d := fast.f(m) - slow.f(m)
				m.buf[db][m.i] = d
				s := sig.f(m)
				return []float64{d, s, d - s}
			}}, nil
		}},
		"ta.stoch": {params: []string{"source", "high", "low", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "high", "low", "length"}, "source", "high", "low", "length"); err != nil {
				return cx{}, err
			}
			rh, bh := c.record(a[1])
			rl, bl := c.record(a[2])
			histH := c.inBlock(a[1])
			histL := c.inBlock(a[2])
			st := c.newBuf(false)
			return numX(func(m *Machine) float64 {
				rh(m)
				rl(m)
				v := a[0].f(m)
				n := length(a[3].f(m))
				hi, _ := windowExtreme(m, histH, bh, n, 1)
				lo, _ := windowExtreme(m, histL, bl, n, -1)
				prev := nan
				if m.i > 0 {
					prev = m.buf[st][m.i-1]
				}
				// A missing source or extreme, or a flat range, keeps the
				// value the last bar had.
				if math.IsNaN(v) || math.IsNaN(hi) || math.IsNaN(lo) || hi == lo {
					m.buf[st][m.i] = prev
					return prev
				}
				m.buf[st][m.i] = 100 * (v - lo) / (hi - lo)
				return m.buf[st][m.i]
			}), nil
		}},
		"ta.cci": {params: []string{"source", "length"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
				return cx{}, err
			}
			rec, b := c.record(a[0])
			return numX(func(m *Machine) float64 {
				v := rec(m)
				w := win(m, b, length(a[1].f(m)))
				if w == nil || anyNaN(w) {
					return nan
				}
				mu := mean(w)
				dev := 0.0
				for _, u := range w {
					dev += math.Abs(u - mu)
				}
				dev /= float64(len(w))
				if dev == 0 {
					return 0
				}
				return (v - mu) / (0.015 * dev)
			}), nil
		}},
		"ta.vwap": {params: []string{"source", "anchor", "stdev_mult"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"source"}, "source"); err != nil {
				return cx{}, err
			}
			return c.vwap(a[0], a[1], a[2]), nil
		}},

		"str.tostring": {params: []string{"value", "format"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			v := a[0]
			if v.k == kStr {
				return v, nil
			}
			if e := c.enums[v.ref.en]; e != nil { // an enum member reads as its name
				if v.konst {
					if name, ok := e.label(v.kv); ok {
						return strX(name), nil
					}
				}
				return cx{k: kStr, s: func(m *Machine) string {
					if name, ok := e.label(v.f(m)); ok {
						return name
					}
					return formatNum(v.f(m), "", m.tick())
				}}, nil
			}
			pattern := a[1]
			return cx{k: kStr, s: func(m *Machine) string {
				p := textAt(pattern, m)
				x := v.f(m)
				if strings.TrimPrefix(p, "format.") == "mintick" { // as the chart's prices: rounded to the tick
					t := m.tick()
					x = math.Round(x/t) * t
				}
				return formatNum(x, p, m.tick())
			}}, nil
		}},
		"str.format": {params: []string{"formatString", "arg…"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{}, errAt(x.t, "str.format 的第一个参数要是文字")
			}
			return cx{k: kStr, s: func(m *Machine) string {
				s := a[0].s(m)
				for j, v := range a[1:] {
					s = replacePattern(s, j, v, m)
					t := ""
					switch v.k {
					case kStr:
						t = v.s(m)
					case kFloat:
						t = formatNum(v.f(m), "", m.tick())
					}
					s = strings.ReplaceAll(s, "{"+strconv.Itoa(j)+"}", t)
				}
				return s
			}}, nil
		}},
		"str.trim": strFn(strings.TrimSpace),
		"str.substring": {params: []string{"source", "begin_pos", "end_pos"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr || !given(a[1]) {
				return cx{}, errAt(x.t, "str.substring 要一段文字和起始位置")
			}
			return cx{k: kStr, s: func(m *Machine) string {
				r := []rune(a[0].s(m))
				n := len(r)
				from := int(math.Round(a[1].f(m)))
				to := n
				if given(a[2]) {
					to = int(math.Round(a[2].f(m)))
				}
				from, to = max(from, 0), min(to, n)
				if from > to {
					return ""
				}
				return string(r[from:to])
			}}, nil
		}},
		"str.tonumber": {params: []string{"string"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{}, errAt(x.t, "str.tonumber 要一段文字")
			}
			return numX(func(m *Machine) float64 {
				v, err := strconv.ParseFloat(strings.TrimSpace(a[0].s(m)), 64)
				if err != nil {
					return nan
				}
				return v
			}), nil
		}},
		"str.startswith": strPair(strings.HasPrefix),
		"str.endswith":   strPair(strings.HasSuffix),
		"str.pos": {params: []string{"source", "str"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || !given(a[1]) || a[0].k != kStr || a[1].k != kStr {
				return cx{}, errAt(x.t, "str.pos 要两段文字")
			}
			return numX(func(m *Machine) float64 {
				if j := strings.Index(a[0].s(m), a[1].s(m)); j >= 0 {
					return float64(len([]rune(a[0].s(m)[:j])))
				}
				return nan
			}), nil
		}},
		"str.repeat": {params: []string{"source", "repeat", "separator"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr || !given(a[1]) {
				return cx{}, errAt(x.t, "str.repeat 要一段文字和次数")
			}
			if given(a[2]) && a[2].k == kStr {
				return cx{k: kStr, s: func(m *Machine) string {
					return echo(m, a[0].s(m), int(math.Round(a[1].f(m))), a[2].s(m))
				}}, nil
			}
			return cx{k: kStr, s: func(m *Machine) string {
				return echo(m, a[0].s(m), int(math.Round(a[1].f(m))), "")
			}}, nil
		}},
		"str.replace": {params: []string{"source", "target", "replacement", "occurrence"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return strReplace(a, x, "str.replace", false)
		}},
		"str.replace_all": {params: []string{"source", "target", "replacement"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return strReplace(a, x, "str.replace_all", true)
		}},
		"str.match": {params: []string{"source", "regex"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || !given(a[1]) || a[0].k != kStr || a[1].k != kStr {
				return cx{}, errAt(x.t, "str.match 要一段文字和一个表达式")
			}
			re, ok := konstStr(a[1], "")
			if !ok { // shortcut: the expression is compiled once, from a constant; a runtime one is not a pattern
				return cx{k: kStr, s: func(*Machine) string { return "" }}, nil
			}
			pat, err := regexp.Compile(re)
			if err != nil {
				return cx{}, errAt(a[1].tok, "str.match 的表达式写错了：%s", err.Error())
			}
			return cx{k: kStr, s: func(m *Machine) string { return pat.FindString(a[0].s(m)) }}, nil
		}},
		"str.split": {params: []string{"string", "separator"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{}, errAt(x.t, "str.split 要一段文字")
			}
			out := numX(func(m *Machine) float64 {
				s := a[0].s(m)
				sep := ""
				if given(a[1]) && a[1].k == kStr {
					sep = a[1].s(m)
				}
				if sep == "" { // an empty separator splits into characters
					parts := make([]string, 0, len([]rune(s)))
					for _, r := range s {
						parts = append(parts, string(r))
					}
					return m.newSArray(parts)
				}
				return m.newSArray(strings.Split(s, sep))
			})
			out.ref = ref{arr: true, elem: "string"}
			return out, nil
		}},
		"str.format_time": {params: []string{"time", "format", "timezone"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || !given(a[1]) || a[0].k != kFloat || a[1].k != kStr {
				return cx{}, errAt(x.t, "str.format_time 要一个时间和格式")
			}
			var tz cx
			if given(a[2]) && a[2].k == kStr {
				tz = a[2]
			}
			return cx{k: kStr, s: func(m *Machine) string {
				loc := m.env.Loc
				if given(tz) {
					loc = pineLoc(tz.s(m), loc)
				}
				return time.UnixMilli(int64(a[0].f(m))).In(loc).Format(pineLayout(a[1].s(m)))
			}}, nil
		}},

		"str.length": {params: []string{"string"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{}, errAt(x.t, "str.length 要一段文字")
			}
			return numX(func(m *Machine) float64 { return float64(len([]rune(a[0].s(m)))) }), nil
		}},
		"str.contains": {params: []string{"source", "str"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || !given(a[1]) || a[0].k != kStr || a[1].k != kStr {
				return cx{}, errAt(x.t, "str.contains 要两段文字")
			}
			return numX(func(m *Machine) float64 { return boolF(strings.Contains(a[0].s(m), a[1].s(m))) }), nil
		}},
		"str.upper": strFn(strings.ToUpper),
		"str.lower": strFn(strings.ToLower),

		"color.new": pure([]string{"color", "transp"}, func(a []cx) func(m *Machine) float64 {
			tr := or(a[1], 0)
			return func(m *Machine) float64 {
				r, g, b, _, ok := Unpack(a[0].f(m))
				t := tr.f(m)
				if !ok || math.IsNaN(t) {
					return nan
				}
				return Pack(r, g, b, alphaOf(t))
			}
		}),
		"color.rgb": pure([]string{"red", "green", "blue", "transp"}, func(a []cx) func(m *Machine) float64 {
			tr := or(a[3], 0)
			return func(m *Machine) float64 {
				r, g, b, t := a[0].f(m), a[1].f(m), a[2].f(m), tr.f(m)
				if math.IsNaN(r + g + b + t) {
					return nan
				}
				return Pack(channel(r), channel(g), channel(b), alphaOf(t))
			}
		}),
		"color.r": channelFn(0), "color.g": channelFn(1), "color.b": channelFn(2), "color.t": channelFn(3),
		"color.from_gradient": pure([]string{"value", "bottom_value", "top_value", "bottom_color", "top_color"}, func(a []cx) func(m *Machine) float64 {
			return func(m *Machine) float64 {
				v, lo, hi := a[0].f(m), a[1].f(m), a[2].f(m)
				r1, g1, b1, a1, ok1 := Unpack(a[3].f(m))
				r2, g2, b2, a2, ok2 := Unpack(a[4].f(m))
				if math.IsNaN(v) || !ok1 || !ok2 {
					return nan
				}
				t := 0.0
				if hi != lo {
					t = min(max((v-lo)/(hi-lo), 0), 1)
				}
				mix := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*t)) }
				return Pack(mix(r1, r2), mix(g1, g2), mix(b1, b2), mix(a1, a2))
			}
		}),

		"timestamp": {params: []string{"timezone", "year", "month", "day", "hour", "minute", "second"}, compile: compileTimestamp},
		"timeframe.change": {params: []string{"timeframe"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{}, errAt(x.t, "timeframe.change 的周期要是文字，如 \"D\"")
			}
			tfFn := a[0].s
			return numX(func(m *Machine) float64 {
				tf := tfFn(m)
				if m.i == 0 || tf == "" || tf == m.env.Period {
					return 1
				}
				return boolF(m.periodOf(tf, m.bars[m.i].T) != m.periodOf(tf, m.bars[m.i-1].T))
			}), nil
		}},
		"timeframe.in_seconds": {params: []string{"timeframe"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) {
				return numX(func(m *Machine) float64 { return float64(m.env.IntervalMs / 1000) }), nil
			}
			if a[0].k != kStr {
				return cx{}, errAt(a[0].tok, "timeframe.in_seconds 的周期要是文字，如 \"D\"")
			}
			tf := a[0].s
			return numX(func(m *Machine) float64 { return float64(tfMillis(tf(m), m.env) / 1000) }), nil
		}},
		"timeframe.from_seconds": {params: []string{"seconds"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"seconds"}, "seconds"); err != nil {
				return cx{}, err
			}
			sec := a[0]
			return cx{k: kStr, simple: sec.simple, s: func(m *Machine) string {
				v := sec.f(m)
				if math.IsNaN(v) || v <= 0 {
					return ""
				}
				return tfFromSeconds(int64(math.Round(v)))
			}}, nil
		}},
		"time":       {params: []string{"timeframe", "session", "timezone"}, compile: compileTimeFn(false)},
		"time_close": {params: []string{"timeframe", "session", "timezone"}, compile: compileTimeFn(true)},
		"ticker.standard": {params: []string{"symbol"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{k: kStr, s: func(m *Machine) string { return m.env.Ticker }}, nil
			}
			sym := a[0]
			return cx{k: kStr, simple: sym.simple, s: func(m *Machine) string {
				return strings.TrimPrefix(sym.s(m), "__ha__:")
			}}, nil
		}},
		"ticker.modify": {params: []string{"tickerid", "session", "adjustment", "backadjustment", "settlement_as_close"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{k: kStr, s: func(m *Machine) string { return m.env.Ticker }}, nil
			}
			return a[0], nil
		}},
		"ticker.heikinashi": {params: []string{"symbol"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{k: kStr, s: func(m *Machine) string { return "__ha__:" + m.env.Ticker }}, nil
			}
			sym := a[0]
			return cx{k: kStr, simple: sym.simple, s: func(m *Machine) string {
				return "__ha__:" + strings.TrimPrefix(sym.s(m), "__ha__:")
			}}, nil
		}},
		// The ticker of another chart type. Its bars are not here, so the id
		// is the plain one, as ticker.modify gives back what it is given.
		"ticker.kagi": {params: []string{"symbol", "param", "style"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return tickerAsIs(a)
		}},
		"ticker.linebreak": {params: []string{"symbol", "param", "style"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return tickerAsIs(a)
		}},
		"ticker.pointfigure": {params: []string{"symbol", "source", "style", "param", "reversal"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return tickerAsIs(a)
		}},
		"ticker.renko": {params: []string{"symbol", "style", "param"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			return tickerAsIs(a)
		}},
		"ticker.inherit": {params: []string{"from_tickerid", "symbol"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[0]) || a[0].k != kStr {
				return cx{k: kStr, s: func(m *Machine) string { return m.env.Ticker }}, nil
			}
			return tickerAsIs(a)
		}},
		"ticker.new": {params: []string{"prefix", "ticker", "session", "adjustment"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if !given(a[1]) || a[1].k != kStr {
				return cx{k: kStr, s: func(m *Machine) string { return m.env.Ticker }}, nil
			}
			pre, tk := a[0], a[1]
			return cx{k: kStr, simple: (!given(pre) || pre.simple) && tk.simple, s: func(m *Machine) string {
				if given(pre) && pre.k == kStr && pre.s(m) != "" {
					return pre.s(m) + ":" + tk.s(m)
				}
				return tk.s(m)
			}}, nil
		}},
	}
	for _, f := range []string{"year", "month", "dayofmonth", "dayofweek", "hour", "minute", "second", "weekofyear"} {
		builtinFuncs[f] = &bfn{params: []string{"time", "timezone"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"time"}, "time"); err != nil {
				return cx{}, err
			}
			part := f
			var tz cx
			if given(a[1]) && a[1].k == kStr {
				tz = a[1]
			}
			return numX(func(m *Machine) float64 {
				t := a[0].f(m)
				if math.IsNaN(t) {
					return nan
				}
				loc := m.env.Loc
				if given(tz) {
					loc = pineLoc(tz.s(m), loc)
				}
				return timePart(time.UnixMilli(int64(t)).In(loc), part)
			}), nil
		}}
	}
	for name, kind := range map[string]string{"input.int": "int", "input.float": "float", "input.bool": "bool",
		"input.source": "source", "input.string": "string", "input.color": "color", "input": "", "input.price": "float",
		"input.timeframe": "timeframe", "input.session": "fixed", "input.symbol": "fixed", "input.text_area": "fixed", "input.time": "fixedNum", "input.enum": "enum"} {
		builtinFuncs[name] = inputFn(kind)
	}
	builtinFuncs["indicator"] = &bfn{params: []string{"title", "shorttitle", "overlay", "format", "precision", "max_labels_count", "max_lines_count", "max_boxes_count", "max_polylines_count"}, global: true, compile: compileIndicator}
	// A library runs as an indicator does, drawing what it plots to show its
	// functions at work; other scripts cannot import it yet.
	builtinFuncs["library"] = &bfn{params: []string{"title", "overlay", "dynamic_requests"}, global: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		c.warn(x.t, "这是%s脚本：OpenBar 按指标运行它，别的脚本还不能 import", lang.T("库"))
		args := make([]cx, 9)
		for i := range args {
			args[i] = cx{k: kMissing}
		}
		args[0], args[2] = a[0], a[1]
		return compileIndicator(c, args, x)
	}}
	builtinFuncs["plot"] = &bfn{params: []string{"series", "title", "color", "linewidth", "style", "trackprice", "histbase", "offset", "join", "editable", "show_last", "display", "format", "precision", "force_overlay", "linestyle"}, global: true, compile: compilePlot}
	builtinFuncs["hline"] = &bfn{params: []string{"price", "title", "color", "linestyle", "linewidth", "editable", "display"}, global: true, compile: compileHline}
	builtinFuncs["barcolor"] = &bfn{params: []string{"color", "offset", "editable", "show_last", "title", "display"}, global: true, compile: compileBarcolor}
	builtinFuncs["bgcolor"] = &bfn{params: []string{"color", "offset", "editable", "show_last", "title", "display", "overlay", "force_overlay"}, global: true, compile: compileBg}
	builtinFuncs["plotshape"] = &bfn{params: []string{"series", "title", "style", "location", "color", "offset", "text", "textcolor", "editable", "size", "show_last", "display", "format", "precision", "force_overlay"}, global: true, compile: shapeFn(false)}
	builtinFuncs["plotchar"] = &bfn{params: []string{"series", "title", "char", "location", "color", "offset", "text", "textcolor", "editable", "size", "show_last", "display", "format", "precision", "force_overlay"}, global: true, compile: shapeFn(true)}
	builtinFuncs["plotarrow"] = &bfn{params: []string{"series", "title", "colorup", "colordown", "offset", "minheight", "maxheight", "editable", "show_last", "display", "format", "precision", "force_overlay"}, global: true, compile: compileArrow}
	builtinFuncs["alertcondition"] = &bfn{params: []string{"condition", "title", "message"}, global: true, compile: compileAlertCond}
	builtinFuncs["alert"] = &bfn{params: []string{"message", "freq"}, compile: compileAlertCall}
	// The volume footprint feed is not here either: its names read na, as the
	// dividends and earnings fields do, and a script walks no rows.
	naFn := func(c *compiler, a []cx, x *callX) (cx, error) { return naX, nil }
	for _, name := range []string{"footprint.buy_volume", "footprint.sell_volume", "footprint.delta",
		"footprint.total_volume", "footprint.poc", "footprint.vah", "footprint.val", "footprint.rows"} {
		builtinFuncs[name] = &bfn{compile: naFn}
	}
	builtinFuncs["footprint.get_row_by_price"] = &bfn{params: []string{"price"}, compile: naFn}
	for _, name := range []string{"volume_row.buy_volume", "volume_row.sell_volume", "volume_row.delta",
		"volume_row.total_volume", "volume_row.up_price", "volume_row.down_price",
		"volume_row.has_buy_imbalance", "volume_row.has_sell_imbalance"} {
		builtinFuncs[name] = &bfn{params: []string{"row"}, compile: naFn}
	}
	// string(x) is the type cast, str.tostring under another name.
	builtinFuncs["string"] = builtinFuncs["str.tostring"]
	initStrategyBuiltins()
}

// tickerAsIs is the id a chart type's ticker keeps here: the plain one, as
// the bars of the other type are not in hand.
func tickerAsIs(a []cx) (cx, error) {
	if len(a) == 0 || !given(a[0]) || a[0].k != kStr {
		return cx{k: kStr, s: func(m *Machine) string { return m.env.Ticker }}, nil
	}
	return a[0], nil
}

func roundHalfUp(v float64) float64 { return math.Floor(v + 0.5) }

func channel(v float64) uint8 { return uint8(min(max(math.Round(v), 0), 255)) }

// alphaOf is the alpha of transparency t, 0 opaque to 100 clear.
func alphaOf(t float64) uint8 { return uint8(math.Round(255 * (1 - min(max(t, 0), 100)/100))) }

func channelFn(k int) *bfn {
	return pure([]string{"color"}, func(a []cx) func(m *Machine) float64 {
		return func(m *Machine) float64 {
			r, g, b, al, ok := Unpack(a[0].f(m))
			if !ok {
				return nan
			}
			switch k {
			case 0:
				return float64(r)
			case 1:
				return float64(g)
			case 2:
				return float64(b)
			}
			return math.Round((1 - float64(al)/255) * 100)
		}
	})
}

func numText(v float64) string {
	if math.IsNaN(v) {
		return "NaN"
	}
	return strconv.FormatFloat(math.Round(v*1e8)/1e8, 'f', -1, 64)
}

func extreme(w []float64, sign float64) float64 {
	r := nan
	for _, v := range w {
		if !math.IsNaN(v) && (math.IsNaN(r) || (v-r)*sign > 0) {
			r = v
		}
	}
	return r
}

// extremeAt is how many bars back from the newest the highest (sign 1) or
// lowest value of w is, negative: the newest of those alike.
func extremeAt(w []float64, sign float64) float64 {
	best, at := nan, nan
	for j := len(w) - 1; j >= 0; j-- {
		if v := w[j]; !math.IsNaN(v) && (math.IsNaN(best) || (v-best)*sign > 0) {
			best, at = v, float64(j-(len(w)-1))
		}
	}
	return at
}

func (c *compiler) deviation(a []cx, x *callX, root bool) (cx, error) {
	if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
		return cx{}, err
	}
	rec, b := c.record(a[0])
	biased := or(a[2], 1)
	hist := c.inBlock(a[0])
	return numX(func(m *Machine) float64 {
		rec(m)
		w := presentWindow(m, hist, b, length(a[1].f(m)))
		if w == nil {
			return nan
		}
		mu := mean(w)
		s := 0.0
		for _, v := range w {
			s += (v - mu) * (v - mu)
		}
		d := float64(len(w))
		if !truth(biased.f(m)) {
			d--
		}
		v := s / d
		if root {
			return math.Sqrt(v)
		}
		return v
	}), nil
}

func (c *compiler) change(a []cx, x *callX, f func(v, old float64) float64) (cx, error) {
	if !given(a[0]) || a[0].k != kFloat {
		return cx{}, errAt(x.t, "%s 少了参数 source", x.fn)
	}
	rec, b := c.record(a[0])
	ln := or(a[1], 1)
	hist := c.inBlock(a[0])
	return numX(func(m *Machine) float64 {
		v := rec(m)
		old := past(m, b, length(ln.f(m)))
		if hist != nil && math.IsNaN(old) { // a bar it did not run on: the source has it
			old = hist(m, length(ln.f(m)))
		}
		return f(v, old)
	}), nil
}

func (c *compiler) cum(src cx) cx {
	hist := c.inBlock(src)
	o := c.newBuf(false)
	return numX(func(m *Machine) float64 {
		v := src.f(m)
		prev := 0.0
		if m.i > 0 && !math.IsNaN(m.buf[o][m.i-1]) {
			prev = m.buf[o][m.i-1]
		} else if hist != nil { // the first bar it ran on after bars it did not: sum them all
			for k := m.i; k > 0; k-- {
				if x := hist(m, k); !math.IsNaN(x) {
					prev += x
				}
			}
		}
		if math.IsNaN(v) { // the bar is na, the total carries on
			m.buf[o][m.i] = prev
			return nan
		}
		prev += v
		m.buf[o][m.i] = prev
		return prev
	})
}

func (c *compiler) allTime(src cx, f func(a, b float64) float64) cx {
	hist := c.inBlock(src)
	o := c.newBuf(false)
	return numX(func(m *Machine) float64 {
		v := src.f(m)
		prev := nan
		if m.i > 0 && !math.IsNaN(m.buf[o][m.i-1]) {
			prev = m.buf[o][m.i-1]
		} else if hist != nil { // likewise: the bars it did not run on are read too
			for k := m.i; k > 0; k-- {
				if x := hist(m, k); !math.IsNaN(x) {
					if math.IsNaN(prev) {
						prev = x
					} else {
						prev = f(x, prev)
					}
				}
			}
		}
		if !math.IsNaN(prev) {
			if math.IsNaN(v) {
				v = prev
			} else {
				v = f(v, prev)
			}
		}
		m.buf[o][m.i] = v
		return v
	})
}

func (c *compiler) cross(a []cx, x *callX, f func(now, before float64) bool) (cx, error) {
	if err := need(x, a, []string{"source1", "source2"}, "source1", "source2"); err != nil {
		return cx{}, err
	}
	ra, ba := c.record(a[0])
	rb, bb := c.record(a[1])
	ha, hb := c.inBlock(a[0]), c.inBlock(a[1])
	return numX(func(m *Machine) float64 {
		p := ra(m) - rb(m)
		q := past(m, ba, 1) - past(m, bb, 1)
		if ha != nil && hb != nil && math.IsNaN(q) { // the bar before, which it may not have run on
			q = ha(m, 1) - hb(m, 1)
		}
		if math.IsNaN(p) || math.IsNaN(q) {
			return 0
		}
		return boolF(f(p, q))
	}), nil
}

func (c *compiler) trend(a []cx, x *callX, sign float64) (cx, error) {
	if err := need(x, a, []string{"source", "length"}, "source", "length"); err != nil {
		return cx{}, err
	}
	rec, b := c.record(a[0])
	hist := c.inBlock(a[0])
	return numX(func(m *Machine) float64 {
		v := rec(m)
		n := length(a[1].f(m))
		if m.i < n || math.IsNaN(v) {
			return 0
		}
		for k := 1; k <= n; k++ {
			old := past(m, b, k)
			if hist != nil {
				old = hist(m, k)
			}
			if (v-old)*sign <= 0 {
				return 0
			}
		}
		return 1
	}), nil
}

// pivot is the value of the bar rightbars back when it is above (sign 1)
// or below all leftbars bars before it and rightbars after it, else na.
func (c *compiler) pivot(a []cx, x *callX, def string, sign float64) (cx, error) {
	src, left, right := a[0], a[1], a[2]
	if !given(right) {
		src, left, right = barX(def), a[0], a[1]
	}
	if !given(src) || !given(left) || !given(right) {
		return cx{}, errAt(x.t, "%s 少了参数", x.fn)
	}
	rec, b := c.record(src)
	hist := c.inBlock(src)
	return numX(func(m *Machine) float64 {
		rec(m)
		l, r := length(left.f(m)), length(right.f(m))
		w := window(m, hist, b, l+r+1)
		if w == nil {
			return nan
		}
		p := w[l]
		if math.IsNaN(p) {
			return nan
		}
		for j, v := range w {
			if j != l && (math.IsNaN(v) || (p-v)*sign <= 0) {
				return nan
			}
		}
		return p
	}), nil
}

// vwap is the volume weighted average of src from the start of each
// trading day, or the bars anchor holds on, on; with a multiplier, that
// and the bands that many standard deviations above and below it.
func (c *compiler) vwap(src, anchor, mult cx) cx {
	pv, vv, p2 := c.newBuf(false), c.newBuf(false), c.newBuf(false)
	calc := func(m *Machine) (float64, float64) {
		p, v := src.f(m), m.bars[m.i].V
		start := m.i == 0
		if given(anchor) {
			start = start || truth(anchor.f(m))
		} else if !start {
			start = m.dayOf(m.bars[m.i].T) != m.dayOf(m.bars[m.i-1].T)
		}
		a, b, s := p*v, v, p*p*v
		if !start {
			a, b, s = a+m.buf[pv][m.i-1], b+m.buf[vv][m.i-1], s+m.buf[p2][m.i-1]
		}
		m.buf[pv][m.i], m.buf[vv][m.i], m.buf[p2][m.i] = a, b, s
		if b == 0 {
			return nan, nan
		}
		w := a / b
		return w, math.Sqrt(math.Max(s/b-w*w, 0))
	}
	if !given(mult) {
		return numX(func(m *Machine) float64 { w, _ := calc(m); return w })
	}
	return cx{k: kTuple, n: 3, tu: func(m *Machine) []float64 {
		w, sd := calc(m)
		k := mult.f(m)
		return []float64{w, w + sd*k, w - sd*k}
	}}
}

func (m *Machine) tick() float64 {
	if m.env.Tick > 0 {
		return m.env.Tick
	}
	return 0.01
}

func (m *Machine) dayOf(t int64) int64 {
	root := m.root()
	root.usedDay = true
	if m.env.DayOf != nil {
		day := m.env.DayOf(t)
		if root.tradingDays == nil {
			root.tradingDays = map[int64]int64{}
		}
		root.tradingDays[t] = day
		return day
	}
	return time.UnixMilli(t).In(m.env.Loc).Truncate(24 * time.Hour).UnixMilli()
}

// periodOf is when the period tf ("D", "W", "M", or minutes) the bar
// opening at t is in starts.
func compileTimeFn(closeTime bool) func(c *compiler, a []cx, x *callX) (cx, error) {
	return func(c *compiler, a []cx, x *callX) (cx, error) {
		var tfFn func(*Machine) string
		if given(a[0]) {
			if a[0].k != kStr {
				return cx{}, errAt(a[0].tok, "time() 的周期要是文字，如 \"D\"")
			}
			tfFn = a[0].s
		}
		var sessFn func(*Machine) string
		if given(a[1]) && a[1].k == kStr {
			sessFn = a[1].s
		}
		var tzFn func(*Machine) string
		if given(a[2]) && a[2].k == kStr {
			tzFn = a[2].s
		}
		return numX(func(m *Machine) float64 {
			bt := m.bars[m.i].T
			if sessFn != nil {
				if sess := strings.TrimSpace(sessFn(m)); sess != "" {
					loc := m.env.Loc
					if tzFn != nil {
						if tz, err := time.LoadLocation(tzFn(m)); err == nil {
							loc = tz
						}
					}
					if !inSession(time.UnixMilli(bt).In(loc), sess) {
						return nan
					}
				}
			}
			tf := ""
			if tfFn != nil {
				tf = tfFn(m)
			}
			start, span := bt, m.env.IntervalMs
			if tf != "" && tf != m.env.Period {
				start, span = m.periodOf(tf, bt), tfMillis(tf, m.env)
			}
			if closeTime {
				return float64(start + span)
			}
			return float64(start)
		}), nil
	}
}

func inSession(at time.Time, spec string) bool {
	hours, days, hasDays := strings.Cut(spec, ":")
	if hasDays && days != "" && !strings.ContainsRune(days, rune('0'+int(at.Weekday())+1)) {
		return false
	}
	cur := at.Hour()*100 + at.Minute()
	for _, part := range strings.Split(hours, ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(part), "-")
		if !ok || len(a) != 4 || len(b) != 4 {
			return true
		}
		s, err1 := strconv.Atoi(a)
		e, err2 := strconv.Atoi(b)
		if err1 != nil || err2 != nil {
			return true
		}
		if s <= e && cur >= s && cur < e || s > e && (cur >= s || cur < e) {
			return true
		}
	}
	return false
}

func (m *Machine) periodOf(tf string, t int64) int64 {
	n, u, ok := parseTF(tf)
	if !ok {
		return t
	}
	at := time.UnixMilli(t).In(m.env.Loc)
	switch u {
	case 'S':
		span := int64(n) * 1000
		return t / span * span
	case 0:
		span := int64(n) * 60_000
		return t / span * span
	case 'D':
		d := m.dayOf(t)
		if n == 1 {
			return d
		}
		span := int64(n) * 86_400_000
		return d / span * span
	case 'W':
		d := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, m.env.Loc)
		mon := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7)).UnixMilli()
		if n == 1 {
			return mon
		}
		span := int64(n) * 7 * 86_400_000
		return mon / span * span
	case 'M':
		m0 := (int(at.Month())-1)/n*n + 1
		return time.Date(at.Year(), time.Month(m0), 1, 0, 0, 0, 0, m.env.Loc).UnixMilli()
	}
	return t
}

func timePart(t time.Time, part string) float64 {
	switch part {
	case "year":
		return float64(t.Year())
	case "month":
		return float64(t.Month())
	case "dayofmonth":
		return float64(t.Day())
	case "dayofweek":
		return float64(t.Weekday()) + 1
	case "hour":
		return float64(t.Hour())
	case "minute":
		return float64(t.Minute())
	case "second":
		return float64(t.Second())
	}
	_, w := t.ISOWeek()
	return float64(w)
}

func compileTimestamp(c *compiler, a []cx, x *callX) (cx, error) {
	var tz, y, mo, d, h, mi, s cx
	switch {
	case given(a[0]) && a[0].k == kStr && (!given(a[1]) || a[1].k == kStr):
		// timestamp("2020-01-01") and timestamp("2020-01-01", "12:30:00").
		date := a[0]
		var clock cx
		if given(a[1]) {
			clock = a[1]
		}
		return numX(func(m *Machine) float64 {
			return pineDate(date.s(m), textAt(clock, m), m.env.Loc)
		}), nil
	case given(a[0]) && a[0].k == kStr: // timestamp("UTC", year, month, …)
		tz, y, mo, d, h, mi, s = a[0], a[1], a[2], a[3], a[4], a[5], a[6]
	case given(a[0]): // timestamp(year, month, …), before the time zone was one
		y, mo, d, h, mi, s = a[0], a[1], a[2], a[3], a[4], a[5]
	default: // by name
		y, mo, d, h, mi, s = a[1], a[2], a[3], a[4], a[5], a[6]
	}
	if !given(y) || !given(mo) || !given(d) {
		return cx{}, errAt(x.t, "timestamp 少了 year、month、day")
	}
	h, mi, s = or(h, 0), or(mi, 0), or(s, 0)
	return numX(func(m *Machine) float64 {
		loc := m.env.Loc
		if given(tz) {
			loc = pineLoc(tz.s(m), loc)
		}
		t := time.Date(int(y.f(m)), time.Month(int(mo.f(m))), int(d.f(m)), int(h.f(m)), int(mi.f(m)), int(s.f(m)), 0, loc)
		return float64(t.UnixMilli())
	}), nil
}

// pineDate reads the date and time text timestamp() takes, in the forms
// TradingView writes them, and is na for text it does not know.
func pineDate(date, clock string, loc *time.Location) float64 {
	s := strings.TrimSpace(date)
	if clock = strings.TrimSpace(clock); clock != "" && !strings.ContainsAny(s, "T ") {
		s += "T" + clock
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return float64(t.UnixMilli())
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil { // a zone in the text wins
		return float64(t.UnixMilli())
	}
	return nan
}

func strFn(f func(string) string) *bfn {
	return &bfn{params: []string{"source"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if !given(a[0]) || a[0].k != kStr {
			return cx{}, errAt(x.t, "%s 要一段文字", x.fn)
		}
		return cx{k: kStr, s: func(m *Machine) string { return f(a[0].s(m)) }}, nil
	}}
}
