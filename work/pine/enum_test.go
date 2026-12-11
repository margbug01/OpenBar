package pine

import (
	"math"
	"strings"
	"testing"

	"candle/market"
)

// An enum is its members' values: from 0 on, or as given.
func TestEnum(t *testing.T) {
	const src = `//@version=6
indicator("Enum")
enum Mode
    up
    down
    flat = 10
sel = input.enum(Mode.down, "Mode")
plot(sel)
plot(Mode.up == 0 ? 1 : 0)
plot(Mode.down == 1 ? 1 : 0)
plot(str.tostring(Mode.flat) == "flat" ? 1 : 0)
plot(Mode.flat)
`
	s, m := run(t, src, closes(1, 2))
	checkPlot(t, m, 0, 1, 1)
	checkPlot(t, m, 1, 1, 1)
	checkPlot(t, m, 2, 1, 1)
	checkPlot(t, m, 3, 1, 1)
	checkPlot(t, m, 4, 10, 10)
	if len(s.Inputs) != 1 {
		t.Fatalf("inputs: %+v", s.Inputs)
	}
	in := s.Inputs[0]
	if in.Kind != "int" || strings.Join(in.Options, ",") != "up,down,flat" || in.Def != 1 {
		t.Fatalf("input: %+v", in)
	}
	if len(in.NumOptions) != 3 || in.NumOptions[2] != 10 {
		t.Fatalf("num options: %+v", in.NumOptions)
	}
}

// A member an enum does not have is an error where it is written.
func TestEnumUnknownMember(t *testing.T) {
	if _, err := Compile("//@version=6\nindicator(\"x\")\nenum M\n    a\nplot(M.b == 0 ? 1 : 0)\n"); err == nil {
		t.Fatal("M.b compiled")
	}
}

// math.random is in [0, 1) with no arguments, an integer within them else,
// and the same on every run of the same script.
func TestMathRandom(t *testing.T) {
	const src = `//@version=6
indicator("Rand")
plot(math.random())
plot(math.random(1, 6))
`
	_, a := run(t, src, closes(1, 2, 3, 4))
	_, b := run(t, src, closes(1, 2, 3, 4))
	for i, v := range a.Plots[0] {
		if v < 0 || v >= 1 {
			t.Fatalf("math.random() at bar %d = %v", i, v)
		}
		if v != b.Plots[0][i] {
			t.Fatalf("math.random() is not the same on a second run: %v, %v", v, b.Plots[0][i])
		}
	}
	for i, v := range a.Plots[1] {
		if v < 1 || v > 6 || v != math.Trunc(v) {
			t.Fatalf("math.random(1, 6) at bar %d = %v", i, v)
		}
	}
}

// every and some read the elements as bools; sort_indices leaves the array
// as it was, and join writes the elements as text.
func TestArrayEverySomeSortIndicesJoin(t *testing.T) {
	const src = `//@version=6
indicator("Arrays")
a = array.from(3, 1, 2)
b = array.from(1, 0)
c = array.from(1, 2)
none = array.new_float(0)
plot(array.every(b) ? 1 : 0)
plot(array.every(c) ? 1 : 0)
plot(array.some(b) ? 1 : 0)
plot(array.some(none) ? 1 : 0)
idx = array.sort_indices(a)
plot(array.join(idx, ",") == "1,2,0" ? 1 : 0)
plot(array.get(a, 0))
desc = a.sort_indices(order.descending)
plot(array.join(desc, ",") == "0,2,1" ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 0)
	checkPlot(t, m, 1, 1)
	checkPlot(t, m, 2, 1)
	checkPlot(t, m, 3, 0)
	checkPlot(t, m, 4, 1)
	checkPlot(t, m, 5, 3)
	checkPlot(t, m, 6, 1)
}

// Arrays of text: split, join, get, set, push and the loop over one.
func TestStringArrays(t *testing.T) {
	const src = `//@version=6
indicator("Text")
parts = str.split("a,b,,c", ",")
plot(array.size(parts) == 4 ? 1 : 0)
plot(array.get(parts, 2) == "" ? 1 : 0)
plot(array.join(parts, "-") == "a-b--c" ? 1 : 0)
s = array.new_string(2, "x")
s.push("y")
s.set(0, "z")
plot(array.join(s, "") == "zxy" ? 1 : 0)
plot(array.size(s) == 3 ? 1 : 0)
idx = s.sort_indices()
plot(array.get(idx, 0) == 1 ? 1 : 0)
n = 0
for p in parts
    n := n + 1
plot(n)
chars = str.split("abc", "")
plot(array.size(chars) == 3 ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	for j := 0; j < 6; j++ {
		checkPlot(t, m, j, 1)
	}
	checkPlot(t, m, 6, 4) // the loop ran over four pieces
	checkPlot(t, m, 7, 1)
}

// The chart's own, and the session's: plain values when the chart gives none.
func TestChartAndSessionVars(t *testing.T) {
	const src = `//@version=6
indicator("Chart")
plot(chart.is_standard ? 1 : 0)
plot(chart.is_heikinashi ? 1 : 0)
plot(session.ispremarket ? 1 : 0)
plot(time_tradingday > 0 ? 1 : 0)
plot(chart.bg_color != na ? 1 : 0)
`
	_, m := run(t, src, []market.Bar{{T: 1_700_000_000_000, O: 1, H: 2, L: 1, C: 1, V: 1}})
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 0)
	checkPlot(t, m, 2, 0)
	checkPlot(t, m, 3, 1)
	checkPlot(t, m, 4, 1)
}

// A var array<string> holds its text from bar to bar.
func TestStringArrayVar(t *testing.T) {
	const src = `//@version=6
indicator("Typed")
var array<string> s = array.new<string>()
s.push(str.tostring(bar_index))
plot(array.size(s))
plot(array.join(s, "") == "012" ? 1 : 0)
`
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, 1, 2, 3)
	checkPlot(t, m, 1, 0, 0, 1) // the text held from bar to bar, not reset
}

// resize grows and shrinks arrays, filling new spots; text arrays too.
func TestArrayResize(t *testing.T) {
	const src = `//@version=6
indicator("Resize")
a = array.from(1, 2)
a.resize(4, 9)
plot(array.size(a))
plot(array.join(a, ",") == "1,2,9,9" ? 1 : 0)
a.resize(1)
plot(array.size(a))
b = array.from("x", "y")
b.resize(3, "z")
plot(array.join(b, "") == "xyz" ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 4)
	checkPlot(t, m, 1, 1)
	checkPlot(t, m, 2, 1)
	checkPlot(t, m, 3, 1)
}

// The arrays a bar makes and drops do not pile up: the sweep takes them.
func TestStringArraysAreSwept(t *testing.T) {
	const src = `//@version=6
indicator("Sweep")
parts = str.split("a,b", ",")
plot(array.size(parts))
`
	_, m := run(t, src, closes(1, 2, 3, 4, 5))
	if n := len(m.arrs.strs); n > 1 {
		t.Fatalf("%d arrays of text still held after five bars", n)
	}
}
