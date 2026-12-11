package pine

import (
	"math"
	"slices"
	"strings"

	"candle/lang"
)

// arrays are a machine's arrays by id. A variable holding an array holds
// its id; ids are never used again, so an id kept from a bar whose arrays
// are gone finds nothing. An array lives while a var reaches it (see
// sweep).
type arrays struct {
	byID map[int][]float64
	strs map[int][]string  // the arrays of text, by the same ids
	mats map[int]*matrixV  // matrices, by the same ids
	maps map[int]*mapV     // maps, by the same ids
	refs map[int]bool      // those of chart.points or objects of the script's own types, which live while they do
	next int

	recording bool         // what a bar changed is noted, to run it again from how it began
	cutoff    int          // ids above this were made by that bar
	before    []arrayPrior // the first value the bar's writes replaced
}

// The kinds of thing an array id holds, for the journal.
const (
	arrNums = iota
	arrStrs
	arrMat
	arrMap
)

type arrayPrior struct {
	id     int
	kind   int
	values []float64
	strs   []string
	mat    *matrixV
	mp     *mapV
	refs   bool
	exists bool
}

// checkpoint rolls back what was changed since the last one when restore is
// set, and starts recording again either way.
func (a *arrays) checkpoint(restore bool) {
	if restore {
		for id := a.cutoff + 1; id <= a.next; id++ {
			delete(a.byID, id)
			delete(a.strs, id)
			delete(a.mats, id)
			delete(a.maps, id)
			delete(a.refs, id)
		}
		for i := len(a.before) - 1; i >= 0; i-- {
			p := a.before[i]
			switch p.kind {
			case arrStrs:
				if p.exists {
					a.strs[p.id] = p.strs
				} else {
					delete(a.strs, p.id)
				}
			case arrMat:
				if p.exists {
					a.mats[p.id] = p.mat
				} else {
					delete(a.mats, p.id)
				}
			case arrMap:
				if p.exists {
					a.maps[p.id] = p.mp
				} else {
					delete(a.maps, p.id)
				}
			default:
				if p.exists {
					a.byID[p.id] = p.values
				} else {
					delete(a.byID, p.id)
				}
			}
			if p.refs {
				a.refs[p.id] = true
			}
		}
		a.next = a.cutoff
	}
	clear(a.before)
	a.before = a.before[:0]
	a.cutoff = a.next
	a.recording = !restore
}

// changing is what id holds before the bar's first write to it: what is
// written from then on is a copy, so the value kept is the one it began with.
func (a *arrays) changing(id, kind int) {
	if !a.recording || id > a.cutoff {
		return
	}
	for i := range a.before {
		if a.before[i].id == id && a.before[i].kind == kind {
			return
		}
	}
	p := arrayPrior{id: id, kind: kind, refs: a.refs[id]}
	switch kind {
	case arrStrs:
		if v, ok := a.strs[id]; ok {
			a.strs[id] = slices.Clone(v)
			p.strs, p.exists = v, true
		}
	case arrMat:
		if v, ok := a.mats[id]; ok {
			a.mats[id] = v.clone()
			p.mat, p.exists = v, true
		}
	case arrMap:
		if v, ok := a.maps[id]; ok {
			a.maps[id] = v.clone()
			p.mp, p.exists = v, true
		}
	default:
		if v, ok := a.byID[id]; ok {
			a.byID[id] = slices.Clone(v)
			p.values, p.exists = v, true
		}
	}
	a.before = append(a.before, p)
}

// maxArray is Pine's limit on an array's size.
const maxArray = 100_000

func (m *Machine) runErr(format string, args ...any) {
	panic(&RunError{Bar: m.i, Msg: lang.F(format, args...)})
}

func (m *Machine) newArray(v []float64, refs bool) float64 {
	if len(v) > maxArray {
		m.runErr("数组最多 %d 个元素", maxArray)
	}
	m.arrs.next++
	m.arrs.byID[m.arrs.next] = v
	if refs {
		if m.arrs.refs == nil {
			m.arrs.refs = map[int]bool{}
		}
		m.arrs.refs[m.arrs.next] = true
	}
	return float64(m.arrs.next)
}

func (m *Machine) newSArray(v []string) float64 {
	if len(v) > maxArray {
		m.runErr("数组最多 %d 个元素", maxArray)
	}
	m.arrs.next++
	if m.arrs.strs == nil {
		m.arrs.strs = map[int][]string{}
	}
	m.arrs.strs[m.arrs.next] = v
	return float64(m.arrs.next)
}

// sarr is the array of text id holds.
func (m *Machine) sarr(id float64) []string {
	if math.IsNaN(id) {
		m.runErr("数组是 na")
	}
	m.arrs.changing(int(id), arrStrs)
	v, ok := m.arrs.strs[int(id)]
	if !ok {
		m.runErr("数组是 na")
	}
	return v
}

// storeS is store for an array of text.
func storeS(m *Machine, id float64, a []string) {
	if len(a) > maxArray {
		m.runErr("数组最多 %d 个元素", maxArray)
	}
	if m.arrs.strs == nil {
		m.arrs.strs = map[int][]string{}
	}
	m.arrs.changing(int(id), arrStrs)
	m.arrs.strs[int(id)] = a
}

func (m *Machine) array(id float64) []float64 {
	if math.IsNaN(id) {
		m.runErr("数组是 na")
	}
	m.arrs.changing(int(id), arrNums)
	v, ok := m.arrs.byID[int(id)]
	if !ok {
		m.runErr("数组是 na")
	}
	return v
}

// index is i of an array of n elements, from the end when negative.
func (m *Machine) index(i float64, n int, upto int) int {
	if !math.IsNaN(i) && i != math.Trunc(i) {
		m.runErr("数组下标要是整数，%v 不是", i)
	}
	k := int(i)
	if k < 0 {
		k += n
	}
	if math.IsNaN(i) || k < 0 || k >= upto {
		m.runErr("数组下标 %v 超出范围（数组有 %d 个元素）", i, n)
	}
	return k
}

// arrOp is a function on an array: what it is given after the array, and
// what it does with the array and those values.
type arrOp struct {
	params  []string
	gives   vkind // kFloat a value, kVoid nothing
	newArr  bool  // the value is an array's id, of what the array holds
	newElem string // what a new array holds, when not what the array it is given does
	elem    bool   // the value is one of its elements
	run     func(m *Machine, id float64, a []float64, v []float64) float64
}

func store(m *Machine, id float64, a []float64) {
	if len(a) > maxArray {
		m.runErr("数组最多 %d 个元素", maxArray)
	}
	m.arrs.changing(int(id), arrNums)
	m.arrs.byID[int(id)] = a
}

func numbers(a []float64) []float64 {
	out := make([]float64, 0, len(a))
	for _, v := range a {
		if !math.IsNaN(v) {
			out = append(out, v)
		}
	}
	return out
}

func sorted(a []float64) []float64 {
	s := numbers(a)
	slices.Sort(s)
	return s
}

func variance(a []float64, biased float64) float64 {
	s := numbers(a)
	n := float64(len(s))
	if n == 0 || biased == 0 && n < 2 {
		return nan
	}
	mean := 0.0
	for _, v := range s {
		mean += v
	}
	mean /= n
	sq := 0.0
	for _, v := range s {
		sq += (v - mean) * (v - mean)
	}
	if biased == 0 {
		return sq / (n - 1)
	}
	return sq / n
}

func eqNa(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

var arrOps = map[string]arrOp{
	"size": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 { return float64(len(a)) }},
	"get": {params: []string{"index"}, gives: kFloat, elem: true, run: func(m *Machine, _ float64, a, v []float64) float64 {
		return a[m.index(v[0], len(a), len(a))]
	}},
	"set": {params: []string{"index", "value"}, gives: kVoid, run: func(m *Machine, _ float64, a, v []float64) float64 {
		a[m.index(v[0], len(a), len(a))] = v[1]
		return nan
	}},
	"push": {params: []string{"value"}, gives: kVoid, run: func(m *Machine, id float64, a, v []float64) float64 {
		store(m, id, append(a, v[0]))
		return nan
	}},
	"unshift": {params: []string{"value"}, gives: kVoid, run: func(m *Machine, id float64, a, v []float64) float64 {
		store(m, id, slices.Insert(a, 0, v[0]))
		return nan
	}},
	"insert": {params: []string{"index", "value"}, gives: kVoid, run: func(m *Machine, id float64, a, v []float64) float64 {
		store(m, id, slices.Insert(a, m.index(v[0], len(a), len(a)+1), v[1]))
		return nan
	}},
	"pop": {gives: kFloat, elem: true, run: func(m *Machine, id float64, a, _ []float64) float64 {
		k := m.index(-1, len(a), len(a))
		store(m, id, a[:k])
		return a[k]
	}},
	"shift": {gives: kFloat, elem: true, run: func(m *Machine, id float64, a, _ []float64) float64 {
		x := a[m.index(0, len(a), len(a))]
		store(m, id, slices.Delete(a, 0, 1))
		return x
	}},
	"remove": {params: []string{"index"}, gives: kFloat, elem: true, run: func(m *Machine, id float64, a, v []float64) float64 {
		k := m.index(v[0], len(a), len(a))
		x := a[k]
		store(m, id, slices.Delete(a, k, k+1))
		return x
	}},
	"clear": {gives: kVoid, run: func(m *Machine, id float64, a, _ []float64) float64 {
		store(m, id, a[:0])
		return nan
	}},
	"resize": {params: []string{"size", "value"}, gives: kVoid, run: func(m *Machine, id float64, a, v []float64) float64 {
		n := int(math.Round(v[0]))
		if math.IsNaN(v[0]) || n < 0 || n > maxArray {
			m.runErr("数组的大小 %v 不对", v[0])
		}
		out := make([]float64, n)
		copy(out, a)
		if !math.IsNaN(v[1]) {
			for i := len(a); i < n; i++ {
				out[i] = v[1]
			}
		}
		store(m, id, out)
		return nan
	}},
	"first": {gives: kFloat, elem: true, run: func(m *Machine, _ float64, a, _ []float64) float64 { return a[m.index(0, len(a), len(a))] }},
	"last":  {gives: kFloat, elem: true, run: func(m *Machine, _ float64, a, _ []float64) float64 { return a[m.index(-1, len(a), len(a))] }},
	"indexof": {params: []string{"value"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		return float64(slices.IndexFunc(a, func(x float64) bool { return eqNa(x, v[0]) }))
	}},
	"lastindexof": {params: []string{"value"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		for k := len(a) - 1; k >= 0; k-- {
			if eqNa(a[k], v[0]) {
				return float64(k)
			}
		}
		return -1
	}},
	// On an array sorted ascending: where value is, or -1; binary_search_leftmost
	// the element left of where it would be, binary_search_rightmost right of it.
	"binary_search": {params: []string{"val"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		if i, ok := slices.BinarySearch(a, v[0]); ok {
			return float64(i)
		}
		return -1
	}},
	"binary_search_leftmost": {params: []string{"val"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		i, ok := slices.BinarySearch(a, v[0])
		if ok {
			return float64(i)
		}
		return float64(i - 1)
	}},
	"binary_search_rightmost": {params: []string{"val"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		j, _ := slices.BinarySearchFunc(a, v[0], func(x, t float64) int {
			if x <= t {
				return -1
			}
			return 1
		}) // the first greater than value
		if j > 0 && a[j-1] == v[0] {
			return float64(j - 1)
		}
		return float64(j)
	}},
	"includes": {params: []string{"value"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		return boolF(slices.ContainsFunc(a, func(x float64) bool { return eqNa(x, v[0]) }))
	}},
	"min": {params: []string{"nth"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		s, k := sorted(a), int(nzOr(v[0], 0))
		if k < 0 || k >= len(s) {
			return nan
		}
		return s[k]
	}},
	"max": {params: []string{"nth"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		s, k := sorted(a), int(nzOr(v[0], 0))
		if k < 0 || k >= len(s) {
			return nan
		}
		return s[len(s)-1-k]
	}},
	"range": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		if s := sorted(a); len(s) > 0 {
			return s[len(s)-1] - s[0]
		}
		return nan
	}},
	"sum": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		t := 0.0
		for _, x := range numbers(a) {
			t += x
		}
		return t
	}},
	"avg": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		s := numbers(a)
		if len(s) == 0 {
			return nan
		}
		t := 0.0
		for _, x := range s {
			t += x
		}
		return t / float64(len(s))
	}},
	"median": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		s := sorted(a)
		if len(s) == 0 {
			return nan
		}
		if len(s)%2 == 1 {
			return s[len(s)/2]
		}
		return (s[len(s)/2-1] + s[len(s)/2]) / 2
	}},
	"mode": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		counts := map[float64]int{}
		best, bestN := nan, 0
		for _, x := range a {
			if math.IsNaN(x) {
				continue
			}
			counts[x]++
			if n := counts[x]; n > bestN || n == bestN && x < best {
				best, bestN = x, n
			}
		}
		return best
	}},
	// every and some read the elements as bools, a number by being not zero,
	// as TradingView does; an array of no elements passes every, fails some.
	"every": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		for _, x := range a {
			if math.IsNaN(x) || x == 0 {
				return 0
			}
		}
		return 1
	}},
	"some": {gives: kFloat, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		for _, x := range a {
			if !math.IsNaN(x) && x != 0 {
				return 1
			}
		}
		return 0
	}},
	// The indexes that would sort the array, leaving it as it is: order.ascending
	// or order.descending, na last either way, ties in the order they came.
	"sort_indices": {params: []string{"order"}, gives: kFloat, newArr: true, newElem: "int", run: func(m *Machine, _ float64, a, v []float64) float64 {
		idx := make([]int, len(a))
		for i := range idx {
			idx[i] = i
		}
		desc := v[0] < 0
		slices.SortStableFunc(idx, func(x, y int) int {
			ax, ay := a[x], a[y]
			xa, ya := math.IsNaN(ax), math.IsNaN(ay)
			switch {
			case xa && ya:
				return 0
			case xa:
				return 1
			case ya:
				return -1
			case desc && ax > ay || !desc && ax < ay:
				return -1
			case ax == ay:
				return 0
			}
			return 1
		})
		out := make([]float64, len(idx))
		for i, k := range idx {
			out[i] = float64(k)
		}
		return m.newArray(out, false)
	}},
	"abs": {gives: kVoid, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		for i, x := range a {
			a[i] = math.Abs(x)
		}
		return nan
	}},
	"covariance": {params: []string{"id2"}, gives: kFloat, run: func(m *Machine, _ float64, a, v []float64) float64 {
		b := m.array(v[0])
		if len(a) != len(b) || len(a) < 2 {
			return nan
		}
		ma, mb := 0.0, 0.0
		for i := range a {
			ma += a[i]
			mb += b[i]
		}
		ma, mb = ma/float64(len(a)), mb/float64(len(b))
		s := 0.0
		for i := range a {
			s += (a[i] - ma) * (b[i] - mb)
		}
		return s / float64(len(a)-1)
	}},
	"percentrank": {params: []string{"index"}, gives: kFloat, run: func(m *Machine, _ float64, a, v []float64) float64 {
		if math.IsNaN(v[0]) || len(a) == 0 {
			return nan
		}
		x := a[m.index(v[0], len(a), len(a))]
		s := numbers(a)
		below := 0
		for _, y := range s {
			if y < x {
				below++
			}
		}
		return 100 * float64(below) / float64(len(s))
	}},
	"percentile_nearest_rank": {params: []string{"percentage"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		s := sorted(a)
		if len(s) == 0 {
			return nan
		}
		p := nzOr(v[0], 0)
		k := 0
		if p >= 100 {
			k = len(s) - 1
		} else if p > 0 {
			k = max(min(int(math.Ceil(p/100*float64(len(s))))-1, len(s)-1), 0)
		}
		return s[k]
	}},
	"percentile_linear_interpolation": {params: []string{"percentage"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		s := sorted(a)
		if len(s) == 0 {
			return nan
		}
		f := max(min(nzOr(v[0], 0), 100), 0) / 100 * float64(len(s)-1)
		i := int(f)
		if i >= len(s)-1 {
			return s[len(s)-1]
		}
		return s[i] + (s[i+1]-s[i])*(f-float64(i))
	}},
	"standardize": {gives: kFloat, newArr: true, run: func(_ *Machine, id float64, a, _ []float64) float64 {
		s := numbers(a)
		mu, sd := 0.0, math.Sqrt(variance(a, 1))
		for _, x := range s {
			mu += x
		}
		if len(s) == 0 || sd == 0 {
			return id
		}
		mu /= float64(len(s))
		for i, x := range a {
			if !math.IsNaN(x) {
				a[i] = (x - mu) / sd
			}
		}
		return id
	}},
	"variance": {params: []string{"biased"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		return variance(a, nzOr(v[0], 1))
	}},
	"stdev": {params: []string{"biased"}, gives: kFloat, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		return math.Sqrt(variance(a, nzOr(v[0], 1)))
	}},
	"reverse": {gives: kVoid, run: func(_ *Machine, _ float64, a, _ []float64) float64 {
		slices.Reverse(a)
		return nan
	}},
	"sort": {params: []string{"order"}, gives: kVoid, run: func(_ *Machine, _ float64, a, v []float64) float64 {
		desc := v[0] < 0
		slices.SortStableFunc(a, func(x, y float64) int {
			switch {
			case math.IsNaN(x) || math.IsNaN(y): // na last
				return boolInt(math.IsNaN(x)) - boolInt(math.IsNaN(y))
			case desc:
				return cmpF(y, x)
			}
			return cmpF(x, y)
		})
		return nan
	}},
	"fill": {params: []string{"value", "index_from", "index_to"}, gives: kVoid, run: func(m *Machine, _ float64, a, v []float64) float64 {
		from, to := 0, len(a)
		if !math.IsNaN(v[1]) {
			from = m.index(v[1], len(a), len(a)+1)
		}
		if !math.IsNaN(v[2]) {
			to = m.index(v[2], len(a), len(a)+1)
		}
		for k := from; k < to; k++ {
			a[k] = v[0]
		}
		return nan
	}},
	"copy": {gives: kFloat, newArr: true, run: func(m *Machine, id float64, a, _ []float64) float64 {
		return m.newArray(slices.Clone(a), m.arrs.refs[int(id)])
	}},
	// slice is a copy of the part: changing it leaves the array as it was,
	// where Pine's is the part itself.
	"slice": {params: []string{"index_from", "index_to"}, gives: kFloat, newArr: true, run: func(m *Machine, id float64, a, v []float64) float64 {
		from, to := m.index(v[0], len(a), len(a)+1), m.index(v[1], len(a), len(a)+1)
		if to < from {
			m.runErr("数组下标 %v 超出范围（数组有 %d 个元素）", v[1], len(a))
		}
		return m.newArray(slices.Clone(a[from:to]), m.arrs.refs[int(id)])
	}},
	"concat": {params: []string{"id2"}, gives: kFloat, newArr: true, run: func(m *Machine, id float64, a, v []float64) float64 {
		store(m, id, append(a, m.array(v[0])...))
		return id
	}},
}

func nzOr(v, d float64) float64 {
	if math.IsNaN(v) {
		return d
	}
	return v
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func cmpF(x, y float64) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// The element types an array.new_… can hold: every one but string is kept
// as numbers, drawings as na since OpenBar draws none.
var arrayElems = map[string]float64{"float": nan, "int": nan, "bool": 0, "color": nan,
	"line": nan, "label": nan, "box": nan, "linefill": nan, "table": nan, "polyline": nan, objPoint: nan}

func init() {
	builtinVars["order.ascending"] = func(*compiler) cx { return konstX(1) }
	builtinVars["order.descending"] = func(*compiler) cx { return konstX(-1) }
}

// arrayCall compiles array.name(…), or recv.name(…) for an array recv.
func (c *compiler) arrayCall(name string, recv *cx, x *callX, sc *scope) (cx, error) {
	c.s.arrays = true
	fn := "array." + name
	if elem, ok := strings.CutPrefix(name, "new_"); ok || name == "from" {
		if recv != nil {
			return cx{}, errAt(x.t, "OpenBar 不认识函数 %s", fn)
		}
		params := []string{"size", "initial_value"}
		def, known := arrayElems[elem]
		if c.types[elem] != nil {
			def, known = nan, true
		}
		if name == "from" {
			params, def, known = []string{"value…"}, nan, true
		}
		if !known && elem != "string" {
			return cx{}, errAt(x.t, "OpenBar 不认识函数 %s", fn)
		}
		var a []cx
		if elem == "string" || name == "from" {
			var err error
			if a, err = c.args(x, params, sc); err != nil {
				return cx{}, err
			}
			if len(a) > 0 && a[0].k == kStr { // array.from("a", "b") is an array of text
				return c.stringArray(x, name, a), nil
			}
			if elem == "string" {
				return c.stringArray(x, name, a), nil
			}
			for _, v := range a {
				if v.k != kFloat && given(v) {
					return cx{}, errAt(v.tok, "%s 的参数要是数值", fn)
				}
			}
		} else {
			var err error
			if a, err = c.arrayArgs(x, params, sc); err != nil {
				return cx{}, err
			}
		}
		if name == "from" && len(a) > 0 {
			elem = a[0].obj
		}
		refs := elem == objPoint || c.types[elem] != nil
		out := numX(func(m *Machine) float64 {
			if name == "from" {
				v := make([]float64, len(a))
				for i, e := range a {
					v[i] = e.f(m)
				}
				return m.newArray(v, refs)
			}
			n, init := 0.0, def
			if given(a[0]) {
				n = a[0].f(m)
			}
			if given(a[1]) {
				init = a[1].f(m)
			}
			if math.IsNaN(n) || n < 0 || n > maxArray {
				m.runErr("数组的大小 %v 不对", n)
			}
			if n != math.Trunc(n) {
				m.runErr("数组的大小要是整数，%v 不是", n)
			}
			v := make([]float64, int(n))
			for i := range v {
				v[i] = init
			}
			return m.newArray(v, refs)
		})
		out.ref = ref{arr: true, elem: elem}
		return out, nil
	}
	if name == "join" {
		return c.arrayJoin(recv, x, sc)
	}
	op, ok := arrOps[name]
	if !ok {
		return cx{}, errAt(x.t, "OpenBar 不认识函数 %s", fn)
	}
	params := op.params
	if recv == nil {
		params = append([]string{"id"}, params...)
	}
	a, err := c.args(x, params, sc)
	if err != nil {
		return cx{}, err
	}
	if recv != nil {
		a = append([]cx{*recv}, a...)
	}
	if !given(a[0]) || !a[0].arr && !isNaX(a[0]) {
		return cx{}, errAt(x.t, "%s 的第一个参数要是数组", fn)
	}
	if a[0].elem == "string" {
		return c.strArrayCall(name, a, x)
	}
	for i, p := range op.params {
		if (p == "id2") != a[i+1].arr && given(a[i+1]) && !isNaX(a[i+1]) {
			return cx{}, errAt(a[i+1].tok, "%s 的参数 %s 不对", fn, p)
		}
		if p != "id2" && given(a[i+1]) && a[i+1].k != kFloat {
			return cx{}, errAt(a[i+1].tok, "%s 的参数要是数值", fn)
		}
	}
	id, rest := a[0], a[1:]
	run := func(m *Machine) float64 {
		v := make([]float64, len(rest))
		for i, e := range rest {
			v[i] = nan
			if given(e) {
				v[i] = e.f(m)
			}
		}
		h := id.f(m)
		return op.run(m, h, m.array(h), v)
	}
	if op.gives == kVoid {
		return cx{k: kVoid, f: run}, nil
	}
	out := numX(run)
	if op.newArr {
		out.ref = id.ref
		if op.newElem != "" {
			out.ref = ref{arr: true, elem: op.newElem}
		}
	} else if op.elem {
		out.ref = id.elemRef()
	}
	return out, nil
}


// stringArray is array.new_string(…) or array.from(…) of text.
func (c *compiler) stringArray(x *callX, name string, a []cx) cx {
	out := numX(func(m *Machine) float64 {
		if name == "from" {
			v := make([]string, len(a))
			for i, e := range a {
				v[i] = textAt(e, m)
			}
			return m.newSArray(v)
		}
		n, init := 0, ""
		if given(a[0]) {
			n = length(a[0].f(m))
		}
		if given(a[1]) {
			init = textAt(a[1], m)
		}
		if n < 0 || n > maxArray {
			m.runErr("数组的大小 %v 不对", n)
		}
		v := make([]string, n)
		for i := range v {
			v[i] = init
		}
		return m.newSArray(v)
	})
	out.ref = ref{arr: true, elem: "string"}
	return out
}

// strArrayCall compiles name on an array of text: a, its arguments compiled,
// a[0] the array. The functions are the array's own, with text in place of
// numbers: a value is text, an index and an order numbers.
func (c *compiler) strArrayCall(name string, a []cx, x *callX) (cx, error) {
	id := a[0]
	get := func(i int) cx { // i counts from the first argument after the array
		if i+1 < len(a) {
			return a[i+1]
		}
		return cx{k: kMissing}
	}
	text := func(i int) (cx, error) {
		v := get(i)
		if !given(v) || isNaX(v) {
			return strX(""), nil
		}
		if v.k != kStr {
			return cx{}, errAt(v.tok, "%s 的参数要是文字", x.fn)
		}
		return v, nil
	}
	sarr := func(m *Machine) []string { return m.sarr(id.f(m)) }
	idx := func(m *Machine, v cx) int {
		s := sarr(m)
		return m.index(v.f(m), len(s), len(s))
	}
	idxUp := func(m *Machine, v cx) int {
		s := sarr(m)
		return m.index(v.f(m), len(s), len(s)+1)
	}
	desc := func(m *Machine) bool {
		if v := get(0); given(v) {
			return v.f(m) < 0
		}
		return false
	}
	switch name {
	case "size":
		return numX(func(m *Machine) float64 { return float64(len(sarr(m))) }), nil
	case "get":
		k := get(0)
		return cx{k: kStr, s: func(m *Machine) string { return sarr(m)[idx(m, k)] }}, nil
	case "set":
		k := get(0)
		v, err := text(1)
		if err != nil {
			return cx{}, err
		}
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			s[idx(m, k)] = v.s(m)
			return nan
		}}, nil
	case "push", "unshift":
		v, err := text(0)
		if err != nil {
			return cx{}, err
		}
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			if name == "push" {
				storeS(m, id.f(m), append(s, v.s(m)))
			} else {
				storeS(m, id.f(m), append([]string{v.s(m)}, s...))
			}
			return nan
		}}, nil
	case "insert":
		k := get(0)
		v, err := text(1)
		if err != nil {
			return cx{}, err
		}
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			at := idxUp(m, k)
			out := make([]string, 0, len(s)+1)
			out = append(out, s[:at]...)
			out = append(out, v.s(m))
			out = append(out, s[at:]...)
			storeS(m, id.f(m), out)
			return nan
		}}, nil
	case "pop", "shift":
		return cx{k: kStr, s: func(m *Machine) string {
			s := sarr(m)
			k := 0
			if name == "pop" {
				k = m.index(-1, len(s), len(s))
			}
			out := s[k]
			storeS(m, id.f(m), slices.Delete(s, k, k+1))
			return out
		}}, nil
	case "remove":
		k := get(0)
		return cx{k: kStr, s: func(m *Machine) string {
			s := sarr(m)
			at := idx(m, k)
			out := s[at]
			storeS(m, id.f(m), slices.Delete(s, at, at+1))
			return out
		}}, nil
	case "clear":
		return cx{k: kVoid, f: func(m *Machine) float64 {
			storeS(m, id.f(m), nil)
			return nan
		}}, nil
	case "resize":
		n := get(0)
		val, err := text(1)
		if err != nil {
			return cx{}, err
		}
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			size := int(math.Round(n.f(m)))
			if math.IsNaN(n.f(m)) || size < 0 || size > maxArray {
				m.runErr("数组的大小 %v 不对", n.f(m))
			}
			out := make([]string, size)
			copy(out, s)
			fill := val.s(m)
			for i := len(s); i < size; i++ {
				out[i] = fill
			}
			storeS(m, id.f(m), out)
			return nan
		}}, nil
	case "first", "last":
		return cx{k: kStr, s: func(m *Machine) string {
			s := sarr(m)
			k := 0
			if name == "last" {
				k = -1
			}
			return s[m.index(float64(k), len(s), len(s))]
		}}, nil
	case "indexof", "lastindexof", "includes":
		v, err := text(0)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			s, t := sarr(m), v.s(m)
			switch name {
			case "includes":
				return boolF(slices.Contains(s, t))
			case "indexof":
				return float64(slices.Index(s, t))
			}
			for k := len(s) - 1; k >= 0; k-- {
				if s[k] == t {
					return float64(k)
				}
			}
			return -1
		}), nil
	case "sort":
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			slices.Sort(s)
			if desc(m) {
				slices.Reverse(s)
			}
			storeS(m, id.f(m), s)
			return nan
		}}, nil
	case "sort_indices":
		out := numX(func(m *Machine) float64 {
			s := sarr(m)
			idx := make([]int, len(s))
			for i := range idx {
				idx[i] = i
			}
			slices.SortStableFunc(idx, func(x, y int) int {
				if desc(m) {
					return strings.Compare(s[y], s[x])
				}
				return strings.Compare(s[x], s[y])
			})
			nums := make([]float64, len(idx))
			for i, k := range idx {
				nums[i] = float64(k)
			}
			return m.newArray(nums, false)
		})
		out.ref = ref{arr: true, elem: "int"}
		return out, nil
	case "reverse":
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			slices.Reverse(s)
			storeS(m, id.f(m), s)
			return nan
		}}, nil
	case "copy":
		out := numX(func(m *Machine) float64 { return m.newSArray(slices.Clone(sarr(m))) })
		out.ref = ref{arr: true, elem: "string"}
		return out, nil
	case "concat":
		v := get(0)
		if !given(v) || !v.arr || v.elem != "string" {
			return cx{}, errAt(x.t, "array.concat 的第二个参数要是文字数组")
		}
		out := numX(func(m *Machine) float64 {
			h := id.f(m)
			storeS(m, h, append(sarr(m), m.sarr(v.f(m))...))
			return h
		})
		out.ref = ref{arr: true, elem: "string"}
		return out, nil
	case "slice":
		from, to := get(0), get(1)
		out := numX(func(m *Machine) float64 {
			s := sarr(m)
			a, b := idxUp(m, from), idxUp(m, to)
			if b < a {
				b = a
			}
			return m.newSArray(slices.Clone(s[a:b]))
		})
		out.ref = ref{arr: true, elem: "string"}
		return out, nil
	case "fill":
		v, err := text(0)
		if err != nil {
			return cx{}, err
		}
		from, to := get(1), get(2)
		return cx{k: kVoid, f: func(m *Machine) float64 {
			s := sarr(m)
			a, b := 0, len(s)
			if given(from) && !math.IsNaN(from.f(m)) {
				a = idxUp(m, from)
			}
			if given(to) && !math.IsNaN(to.f(m)) {
				b = idxUp(m, to)
			}
			for k := a; k < b; k++ {
				s[k] = v.s(m)
			}
			return nan
		}}, nil
	case "every", "some":
		return numX(func(m *Machine) float64 {
			for _, t := range sarr(m) {
				if name == "every" && t == "" {
					return 0
				}
				if name == "some" && t != "" {
					return 1
				}
			}
			return boolF(name == "every")
		}), nil
	}
	return cx{}, errAt(x.t, "OpenBar 不认识函数 array.%s", name)
}

// arrayJoin compiles array.join(id, separator): the elements as text, with
// the separator between them.
func (c *compiler) arrayJoin(recv *cx, x *callX, sc *scope) (cx, error) {
	params := []string{"separator"}
	if recv == nil {
		params = []string{"id", "separator"}
	}
	a, err := c.args(x, params, sc)
	if err != nil {
		return cx{}, err
	}
	if recv != nil {
		a = append([]cx{*recv}, a...)
	}
	if !given(a[0]) || !a[0].arr && !isNaX(a[0]) {
		return cx{}, errAt(x.t, "array.join 的第一个参数要是数组")
	}
	sep := strX("")
	if given(a[1]) && a[1].k == kStr {
		sep = a[1]
	}
	id := a[0]
	return cx{k: kStr, s: func(m *Machine) string {
		if id.elem == "string" {
			return strings.Join(m.sarr(id.f(m)), sep.s(m))
		}
		arr := m.array(id.f(m))
		parts := make([]string, len(arr))
		for i, v := range arr {
			parts[i] = formatNum(v, "", m.tick())
		}
		return strings.Join(parts, sep.s(m))
	}}, nil
}

// arrayArgs are a call's arguments, numbers all: strings have no arrays yet.
func (c *compiler) arrayArgs(x *callX, params []string, sc *scope) ([]cx, error) {
	a, err := c.args(x, params, sc)
	if err != nil {
		return nil, err
	}
	for _, v := range a {
		if v.k == kStr {
			return nil, errAt(v.tok, "OpenBar 还不支持文字的数组")
		}
		if given(v) && v.k != kFloat {
			return nil, errAt(v.tok, "%s 的参数要是数值", x.fn)
		}
	}
	return a, nil
}

// forIn compiles for x in a and for [i, x] in a.
func (c *compiler) forIn(st *forInS, sc *scope) (func(*Machine), error) {
	arr, err := c.expr(st.arr, sc)
	if err != nil {
		return nil, err
	}
	if !arr.arr {
		return nil, errAt(st.arr.at(), "for … in 后面要是数组")
	}
	inner := &scope{parent: sc, vars: map[string]*variable{}}
	idx := -1
	if st.idx != "" {
		idx = c.newBuf(false)
		inner.vars[st.idx] = &variable{k: kFloat, slot: idx, tok: st.t}
	}
	textual := arr.elem == "string"
	val := c.newBuf(false)
	if textual {
		val = c.newStr()
		inner.vars[st.v] = &variable{k: kStr, slot: val, tok: st.t}
	} else {
		inner.vars[st.v] = &variable{k: kFloat, slot: val, ref: arr.elemRef(), tok: st.t}
	}
	c.local++
	c.loops++
	body, err := c.block(st.body, inner)
	c.local--
	c.loops--
	if err != nil {
		return nil, err
	}
	return func(m *Machine) {
		id := arr.f(m)
		for n := 0; ; n++ {
			if textual {
				s := m.sarr(id)
				if n >= len(s) {
					return
				}
				m.loop(n)
				if idx >= 0 {
					m.buf[idx][m.i] = float64(n)
				}
				m.str[val] = s[n]
				runBlock(m, body)
				if m.jump == jumpBreak {
					m.jump = 0
					return
				}
				m.jump = 0
				continue
			}
			a := m.array(id)
			if n >= len(a) {
				return
			}
			m.loop(n)
			if idx >= 0 {
				m.buf[idx][m.i] = float64(n)
			}
			m.buf[val][m.i] = a[n]
			runBlock(m, body)
			if m.jump == jumpBreak {
				m.jump = 0
				return
			}
			m.jump = 0
		}
	}, nil
}
