package pine

import (
	"math"
	"slices"
)

// pivotTypes are the kinds of pivot point ta.pivot_point_levels takes.
var pivotTypes = []string{"Traditional", "Fibonacci", "Woodie", "Classic", "DM", "Camarilla"}

// pivotPointLevels compiles ta.pivot_point_levels(type, anchor, developing):
// the levels of the period that ran from the previous true anchor to this
// one, as an array of 11 numbers in the order of the levels below, na for
// the levels the type has none of. A period starts at the first bar and at
// each bar anchor is true on; the levels a closed period gave hold until the
// next one closes. With developing they are worked out from the bars of the
// running period so far, this bar included.
func (c *compiler) pivotPointLevels(a []cx, x *callX) (cx, error) {
	typ, anchor := a[0], a[1]
	if !given(typ) || typ.k != kStr {
		return cx{}, errAt(x.t, "ta.pivot_point_levels 的第一个参数要是文字")
	}
	if !given(anchor) {
		return cx{}, errAt(x.t, "ta.pivot_point_levels 少了参数 anchor")
	}
	dev := false
	if given(a[2]) {
		if !a[2].konst || a[2].k != kFloat {
			return cx{}, errAt(a[2].tok, "ta.pivot_point_levels 的 developing 要是固定的真假值")
		}
		dev = truth(a[2].kv)
	}
	if typ.konst {
		if !slices.Contains(pivotTypes, typ.ks) {
			return cx{}, errAt(typ.tok, "ta.pivot_point_levels 不认识类型 %s", typ.ks)
		}
		// Woodie's pivot weighs the open of the period that follows, which a
		// running period does not have.
		if dev && typ.ks == "Woodie" {
			return cx{}, errAt(x.t, "Woodie 的 pivot 没有 developing 的值")
		}
	}
	// b holds the period's open, high, low, close and its 11 levels, each
	// kept from bar to bar as the buffers of a window are.
	b := make([]int, 4+len(pivotLevelNames))
	for i := range b {
		b[i] = c.newBuf(false)
	}
	out := numX(func(m *Machine) float64 {
		kind := typ.s(m)
		if !slices.Contains(pivotTypes, kind) {
			m.runErr("ta.pivot_point_levels 不认识类型 %s", kind)
		}
		bar := m.bars[m.i]
		prevClose := nan
		if m.i > 0 {
			prevClose = m.bars[m.i-1].C
		}
		o, h, l, cl := past(m, b[0], 1), past(m, b[1], 1), past(m, b[2], 1), past(m, b[3], 1)
		lv := make([]float64, len(pivotLevelNames))
		for i := range lv {
			lv[i] = past(m, b[4+i], 1)
		}
		switch {
		case !math.IsNaN(o) && truth(anchor.f(m)):
			// The period closed on the chart's previous bar, whether or not
			// the call ran there.
			if !math.IsNaN(prevClose) {
				cl = prevClose
			}
			lv = pivotLevels(kind, o, h, l, cl, bar.O)
			o, h, l, cl = bar.O, bar.H, bar.L, bar.C
		case !math.IsNaN(o):
			h = math.Max(h, bar.H)
			l = math.Min(l, bar.L)
			cl = bar.C
		default:
			o, h, l, cl = bar.O, bar.H, bar.L, bar.C
			if truth(anchor.f(m)) {
				// No period to close yet: this bar's own range, measured with
				// the chart's previous close.
				lv = pivotLevels(kind, o, h, l, prevClose, bar.O)
			}
		}
		m.buf[b[0]][m.i], m.buf[b[1]][m.i], m.buf[b[2]][m.i], m.buf[b[3]][m.i] = o, h, l, cl
		for i, v := range lv {
			m.buf[b[4+i]][m.i] = v
		}
		levels := lv
		if dev {
			levels = pivotLevels(kind, o, h, l, cl, o)
		}
		return m.newArray(levels, false)
	})
	out.ref = ref{arr: true, elem: "float"}
	return out, nil
}

// pivotLevelNames are the levels ta.pivot_point_levels returns, in order.
var pivotLevelNames = []string{"P", "R1", "S1", "R2", "S2", "R3", "S3", "R4", "S4", "R5", "S5"}

// pivotLevels are the levels of kind for the period o, h, l, cl; nextOpen is
// the open Woodie's pivot uses. A level the type has none of is na.
func pivotLevels(kind string, o, h, l, cl, nextOpen float64) []float64 {
	out := make([]float64, len(pivotLevelNames))
	for i := range out {
		out[i] = nan
	}
	set := func(name string, v float64) {
		if i := slices.Index(pivotLevelNames, name); i >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
			out[i] = v
		}
	}
	typ := (h + l + cl) / 3
	rng := h - l
	switch kind {
	case "Traditional":
		set("P", typ)
		set("R1", typ*2-l)
		set("S1", typ*2-h)
		set("R2", typ+rng)
		set("S2", typ-rng)
		set("R3", typ*2+(h-2*l))
		set("S3", typ*2-(2*h-l))
		set("R4", typ*3+(h-3*l))
		set("S4", typ*3-(3*h-l))
		set("R5", typ*4+(h-4*l))
		set("S5", typ*4-(4*h-l))
	case "Fibonacci":
		set("P", typ)
		set("R1", typ+0.382*rng)
		set("S1", typ-0.382*rng)
		set("R2", typ+0.618*rng)
		set("S2", typ-0.618*rng)
		set("R3", typ+rng)
		set("S3", typ-rng)
	case "Woodie":
		p := (h + l + 2*nextOpen) / 4
		set("P", p)
		set("R1", p*2-l)
		set("S1", p*2-h)
		set("R2", p+rng)
		set("S2", p-rng)
		up, down := h+2*(p-l), l-2*(h-p)
		set("R3", up)
		set("S3", down)
		set("R4", up+rng)
		set("S4", down-rng)
	case "Classic":
		set("P", typ)
		set("R1", typ*2-l)
		set("S1", typ*2-h)
		for _, m := range []struct {
			k     float64
			up, dn string
		}{{1, "R2", "S2"}, {2, "R3", "S3"}, {3, "R4", "S4"}} {
			set(m.up, typ+m.k*rng)
			set(m.dn, typ-m.k*rng)
		}
	case "DM":
		var x float64
		switch {
		case cl < o:
			x = h + 2*l + cl
		case cl > o:
			x = 2*h + l + cl
		default:
			x = h + l + 2*cl
		}
		set("P", x/4)
		set("R1", x/2-l)
		set("S1", x/2-h)
	default: // Camarilla
		set("P", typ)
		for _, f := range []struct {
			k     float64
			up, dn string
		}{{1.1 / 12, "R1", "S1"}, {1.1 / 6, "R2", "S2"}, {1.1 / 4, "R3", "S3"}, {1.1 / 2, "R4", "S4"}} {
			set(f.up, cl+rng*f.k)
			set(f.dn, cl-rng*f.k)
		}
		upper := h / l * cl
		set("R5", upper)
		set("S5", cl-(upper-cl))
	}
	return out
}
