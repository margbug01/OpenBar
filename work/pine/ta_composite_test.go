package pine

import (
	"math"
	"testing"

	"candle/market"
)

func plotAt(t *testing.T, src string, bars []market.Bar, j int) float64 {
	t.Helper()
	_, m := run(t, src, bars)
	return m.Plots[j][len(bars)-1]
}

// The bands take the window's mean and its deviation, the indivices their
// own sums, and the stateful ones carry their stop from bar to bar.
func TestTaCompositeValues(t *testing.T) {
	cs := make([]float64, 40)
	for i := range cs {
		cs[i] = float64(i + 1)
	}
	bars := closes(cs...)

	// Bollinger: the basis is the window's mean.
	bands := `indicator("bb")
[b, u, l] = ta.bb(close, 20, 2)
plot(b)
plot(u)
plot(l)`
	basis := plotAt(t, bands, bars, 0)
	mu, sq := 0.0, 0.0
	for _, c := range cs[20:] {
		mu += c
	}
	mu /= 20
	for _, c := range cs[20:] {
		sq += (c - mu) * (c - mu)
	}
	sd := math.Sqrt(sq / 20)
	if !near(basis, mu) {
		t.Fatalf("basis %v, mean %v", basis, mu)
	}
	if up, lo := plotAt(t, bands, bars, 1), plotAt(t, bands, bars, 2); !near(up, mu+2*sd) || !near(lo, mu-2*sd) {
		t.Fatalf("bands %v %v, want %v %v", up, lo, mu+2*sd, mu-2*sd)
	}
	if w := plotAt(t, `indicator("w")
plot(ta.bbw(close, 20, 2))`, bars, 0); !near(w, 4*sd/mu) {
		t.Fatalf("bbw %v, want %v", w, 4*sd/mu)
	}

	// Williams %R: the close against the window's range, -100 at the low.
	wpr := plotAt(t, `indicator("r")
plot(ta.wpr(14))`, bars, 0)
	if want := -100.0 * (41 - 40) / (41 - 26); !near(wpr, want) {
		t.Fatalf("wpr %v, want %v", wpr, want)
	}

	// Keltner, DMI and the others on bars with volume: in their ranges.
	bumpy := testBars(300)
	kc := `indicator("kc")
[b, u, l] = ta.kc(close, 20, 2)
plot(b)
plot(u)
plot(l)`
	k, ku, kl := plotAt(t, kc, bumpy, 0), plotAt(t, kc, bumpy, 1), plotAt(t, kc, bumpy, 2)
	if !(kl < k && k < ku) {
		t.Fatalf("keltner out of order: %v %v %v", kl, k, ku)
	}
	if w := plotAt(t, `indicator("kw")
plot(ta.kcw(close, 20, 2))`, bumpy, 0); !(w > 0) {
		t.Fatalf("kcw %v", w)
	}
	dmi := `indicator("d")
[p, m, a] = ta.dmi(14, 14)
plot(p)
plot(m)
plot(a)`
	for j := 0; j < 3; j++ {
		if v := plotAt(t, dmi, bumpy, j); v < 0 || v > 100 {
			t.Fatalf("dmi %d is %v", j, v)
		}
	}
	for _, c := range []struct {
		name, src string
		lo, hi    float64
	}{
		{"mfi", `indicator("m")
plot(ta.mfi(hlc3, 14))`, 0, 100},
		{"tsi", `indicator("t")
plot(ta.tsi(close, 13, 25))`, -100, 100},
		{"iii", `indicator("i")
plot(ta.iii(hlc3, 14))`, -1e9, 1e9},
		{"rci", `indicator("c")
plot(ta.rci(close, 9))`, -100, 100},
		{"cog", `indicator("g")
plot(ta.cog(close, 10))`, -10, 0},
		{"mode", `indicator("o")
plot(ta.mode(close, 10))`, 0, 1e9},
		{"nearest", `indicator("n")
plot(ta.percentile_nearest_rank(close, 10, 50))`, 0, 1e9},
		{"linear", `indicator("l")
plot(ta.percentile_linear_interpolation(close, 10, 50))`, 0, 1e9},
	} {
		if v := plotAt(t, c.src, bumpy, 0); math.IsNaN(v) || v < c.lo || v > c.hi {
			t.Errorf("%s is %v, want %v..%v", c.name, v, c.lo, c.hi)
		}
	}

	// The running totals grow by their own steps.
	for _, c := range []struct {
		name, src string
	}{
		{"pvt", `indicator("p")
plot(ta.pvt)`},
		{"wad", `indicator("w")
plot(ta.wad)`},
		{"wvad", `indicator("v")
plot(ta.wvad)`},
	} {
		if v := plotAt(t, c.src, bumpy, 0); math.IsNaN(v) || v == 0 {
			t.Errorf("%s is %v", c.name, v)
		}
	}

	// The stop of SAR stays inside the bars it walked over.
	sar := plotAt(t, `indicator("s")
plot(ta.sar(0.02, 0.02, 0.2))`, bumpy, 0)
	if math.IsNaN(sar) {
		t.Fatal("sar is na")
	}
	hi, lo := bumpy[250].H, bumpy[250].L
	for _, b := range bumpy[250:] {
		hi, lo = math.Max(hi, b.H), math.Min(lo, b.L)
	}
	if sar < lo || sar > hi {
		t.Fatalf("sar %v outside %v..%v", sar, lo, hi)
	}

	// Supertrend: a direction, and the line on the other side of the close.
	st := `indicator("st")
[v, d] = ta.supertrend(3, 10)
plot(v)
plot(d)`
	v, d := plotAt(t, st, bumpy, 0), plotAt(t, st, bumpy, 1)
	c := bumpy[len(bumpy)-1].C
	if d != 1 && d != -1 {
		t.Fatalf("direction %v", d)
	}
	if d == -1 && v > c || d == 1 && v < c { // -1 is the uptrend, its line below the close
		t.Fatalf("supertrend %v on the wrong side of %v with %v", v, c, d)
	}
}

func TestArrayTools(t *testing.T) {
	src := `indicator("a")
a = array.from(4, 1, 3, 1)
plot(array.mode(a))
plot(array.percentile_nearest_rank(a, 50))
plot(array.percentile_linear_interpolation(a, 50))
plot(array.covariance(a, a))
plot(array.percentrank(a, 1))
standard = array.standardize(a)
plot(array.get(a, 0))
array.abs(a)
plot(array.get(a, 0))`
	bars := closes(1, 2, 3)
	sd := math.Sqrt(6.75 / 4)
	want := []float64{1, 1, 2, 2.25, 0, (4 - 2.25) / sd, (4 - 2.25) / sd}
	for j, w := range want {
		if v := plotAt(t, src, bars, j); !near(v, w) {
			t.Errorf("plot %d is %v, want %v", j, v, w)
		}
	}
}

func TestTableSetters(t *testing.T) {
	src := `indicator("t")
var table tb = table.new(position.top_right, 2, 2)
if barstate.islast
    table.cell(tb, 0, 0, "a")
    table.cell_set_text(tb, 0, 0, "b")
    table.cell_set_text_size(tb, 0, 1, 18)
    table.cell_set_width(tb, 0, 1, 90)
    table.cell_set_tooltip(tb, 1, 1, "tip")
    table.set_border_width(tb, 1)
    table.set_border_color(tb, color.white)
    table.set_frame_width(tb, 2)
    table.set_position(tb, position.bottom_left)
    table.clear(tb)
plot(close)`
	_, m := run(t, src, closes(1, 2, 3))
	tb := m.Tables()[0]
	for i, c := range tb.Cells {
		if c.Set {
			t.Fatalf("cell %d set after clear: %+v", i, c)
		}
	}
	if tb.Position != PosBottomLeft || tb.BorderWidth != 1 || tb.FrameWidth != 2 || tb.Border == nan {
		t.Fatalf("table %+v", tb)
	}

	src = `indicator("d")
var table tb = table.new(position.top_right, 1, 1)
if barstate.islast
    table.cell(tb, 0, 0, "x")
    table.delete(tb)
plot(close)`
	if _, m := run(t, src, closes(1, 2, 3)); len(m.Tables()) != 0 {
		t.Fatalf("table not deleted")
	}

	// A merged cell covers the rectangle from its top left.
	src = `indicator("m")
var table tb = table.new(position.top_right, 3, 2)
if barstate.islast
    table.cell(tb, 0, 0, "wide")
    table.cell(tb, 1, 0, "b")
    table.merge_cells(tb, 0, 0, 1, 1)
plot(close)`
	tb = run2(t, src)
	if c := tb.Cell(0, 0); c == nil || !c.Set || c.Text != "wide" {
		t.Fatalf("merged cell %+v", c)
	}
	want := TableMerge{Col0: 0, Row0: 0, Col1: 1, Row1: 1}
	if len(tb.Merges) != 1 || tb.Merges[0] != want {
		t.Fatalf("merges %+v, want %+v", tb.Merges, want)
	}
}

func run2(t *testing.T, src string) Table {
	t.Helper()
	_, m := run(t, src, closes(1, 2, 3))
	return m.Tables()[0]
}

func TestStrFunctions(t *testing.T) {
	src := `indicator("s")
var table tb = table.new(position.top_right, 1, 8)
if barstate.islast
    table.cell(tb, 0, 0, str.trim("  a b  "))
    table.cell(tb, 0, 1, str.substring("hello", 1, 4))
    table.cell(tb, 0, 2, str.repeat("ab", 3, "-"))
    table.cell(tb, 0, 3, str.replace("aXbXc", "X", "-"))
    table.cell(tb, 0, 4, str.replace("aXbXc", "X", "-", 1))
    table.cell(tb, 0, 5, str.replace_all("aXbXc", "X", "-"))
    table.cell(tb, 0, 6, str.format_time(1700000000000, "yyyy-MM-dd HH:mm", "UTC"))
    table.cell(tb, 0, 7, str.match("price 12.5 ok", "[0-9]+.[0-9]+"))
plot(close)`
	_, m := run(t, src, closes(1, 2, 3))
	cells := m.Tables()[0].Cells
	// str.replace counts its occurrence from zero, and the first one by default.
	want := []string{"a b", "ell", "ab-ab-ab", "a-bXc", "aXb-c", "a-b-c", "2023-11-14 22:13", "12.5"}
	for i, w := range want {
		if got := cells[i].Text; got != w {
			t.Errorf("cell %d is %q, want %q", i, got, w)
		}
	}

	nums := `indicator("n")
plot(str.tonumber(" 12.5 "))
plot(str.pos("hello world", "world"))
plot(str.startswith("hello", "he") ? 1 : 0)
plot(str.endswith("hello", "lo") ? 1 : 0)`
	for j, w := range []float64{12.5, 6, 1, 1} {
		if v := plotAt(t, nums, closes(1, 2), j); !near(v, w) {
			t.Errorf("plot %d is %v, want %v", j, v, w)
		}
	}
}
