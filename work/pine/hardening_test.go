package pine

import (
	"strings"
	"testing"

	"candle/market"
)

// halfHour is bars half an hour apart: two of them to the hour.
func halfHour(cs ...float64) []market.Bar {
	bars := make([]market.Bar, len(cs))
	for i, c := range cs {
		bars[i] = market.Bar{T: int64(i) * 1_800_000, O: c, H: c + 1, L: c - 1, C: c, V: 1}
	}
	return bars
}

var halfHourEnv = Env{IntervalMs: 1_800_000, Period: "30", Ticker: "X"}

// A script nested past maxDepth stops with an error: the parser recurses, and
// 200000 brackets used to run the whole process out of stack.
func TestDeepBracketsStop(t *testing.T) {
	src := "indicator(\"x\")\nplot(" + strings.Repeat("(", 200_000) + "1" + strings.Repeat(")", 200_000) + ")"
	_, err := Compile(src)
	if err == nil || !strings.Contains(err.Error(), "层以上") {
		t.Fatalf("err %v", err)
	}
}

// A long flat sum nests as it compiles, and stops the same way.
func TestLongSumStops(t *testing.T) {
	src := "indicator(\"x\")\nplot(" + strings.TrimSuffix(strings.Repeat("1+", 200_000), "+") + ")"
	_, err := Compile(src)
	if err == nil || !strings.Contains(err.Error(), "层以上") {
		t.Fatalf("err %v", err)
	}
}

// request.security works on matrices: its own machine has the stores.
func TestSecurityMatrix(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nplot(request.security(syminfo.tickerid, \"60\", matrix.rows(matrix.new<float>(2, 2, 1))))")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, halfHour(1, 2, 3), nil, 0, halfHourEnv)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	// The first hour has no hour before it; the second one's last bar (the
	// one at 3.6e6 is the next hour's) closes it, so it reads 2 from there on.
	checkPlot(t, m, 0, na, 2, 2)
}

// A table cell outside the grid is an error, as TradingView's is.
func TestTableCellOutOfGrid(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nt = table.new(position.top_right, 2, 2)\ntable.cell(t, 5, 9, \"far\")\nplot(close)")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1, 2), nil, 0, Env{})
	if m.Err == nil || !strings.Contains(m.Err.Error(), "超出范围") {
		t.Fatalf("err %v", m.Err)
	}
}

// str.repeat stops before it builds more than a chart can hold.
func TestStrRepeatTooBig(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nplot(str.length(str.repeat(\"x\", 100000000)))")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1), nil, 0, Env{})
	if m.Err == nil || !strings.Contains(m.Err.Error(), "字符") {
		t.Fatalf("err %v", m.Err)
	}
}

// An array index is a whole number: 1.5 is no place in the array.
func TestArrayIndexIsWhole(t *testing.T) {
	s, err := Compile("indicator(\"x\")\na = array.from(10, 20, 30)\nplot(array.get(a, 1.5))")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1), nil, 0, Env{})
	if m.Err == nil || !strings.Contains(m.Err.Error(), "整数") {
		t.Fatalf("err %v", m.Err)
	}
}

// So is an array's size.
func TestArraySizeIsWhole(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nplot(array.size(array.new<float>(2.7)))")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1), nil, 0, Env{})
	if m.Err == nil || !strings.Contains(m.Err.Error(), "大小") {
		t.Fatalf("err %v", m.Err)
	}
}

// A table made every bar keeps only the newest few: a script that makes one
// in its body, not in a var, would otherwise hold one per bar.
func TestTablesPerBarCapped(t *testing.T) {
	n := 40
	cs := make([]float64, n)
	for i := range cs {
		cs[i] = float64(i)
	}
	src := "indicator(\"x\")\nt = table.new(position.top_right, 1, 1)\ntable.cell(t, 0, 0, \"x\")\nplot(close)"
	_, m := run(t, src, closes(cs...))
	if got := len(m.Tables()); got > maxTables {
		t.Fatalf("%d tables kept, want at most %d", got, maxTables)
	}
}

// Nested loops multiply, so one bar's loops are counted together: 2000×2000
// would run for minutes on the thread that draws.
func TestLoopBudgetPerBar(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nx = 0.0\nfor i = 0 to 2000\n    for j = 0 to 2000\n        x += 1\nplot(x)")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1), nil, 0, Env{})
	if m.Err == nil || !strings.Contains(m.Err.Error(), "循环跑了") {
		t.Fatalf("err %v", m.Err)
	}
}

// A var holding an array and a temp matrix in one bar do not keep each other
// alive: they share one id space now.
func TestRefsKeepOnlyTheirOwn(t *testing.T) {
	s, err := Compile("indicator(\"x\")\nvar array<float> a = array.from(1, 2)\nmt = matrix.new<float>(2, 2, 1)\nplot(array.get(a, 0) + matrix.get(mt, 0, 0))")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1, 2, 3), nil, 0, Env{})
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	if got := len(m.arrs.byID); got != 1 {
		t.Fatalf("%d arrays alive, want the var's one", got)
	}
	if got := len(m.arrs.mats); got != 0 {
		t.Fatalf("%d matrices alive, want none", got)
	}
}

// A call that leaves out an argument the function reads is an error, not a
// crash while the call is worked out ahead of the run.
func TestMissingArgumentIsAnError(t *testing.T) {
	for _, src := range []string{
		"//@version=6\nindicator(\"x\")\nplot(math.abs())\n",
		"//@version=6\nindicator(\"x\")\nplot(color.new())\n",
	} {
		if _, err := Compile(src); err == nil {
			t.Fatalf("%q compiled", src)
		}
	}
}
