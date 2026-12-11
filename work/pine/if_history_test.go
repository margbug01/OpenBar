package pine

import (
	"math"
	"testing"
)

// A series function called inside an if still sees every bar before it: the
// window it needs comes from the source's own past, not from a buffer the
// block had no chance to fill.
func TestSeriesInABlock(t *testing.T) {
	cases := []struct{ name, plain, inside string }{
		{"atr", "plot(ta.atr(14))", "out := ta.atr(14)"},
		{"rsi", "plot(ta.rsi(close, 14))", "out := ta.rsi(close, 14)"},
		{"ema", "plot(ta.ema(close, 20))", "out := ta.ema(close, 20)"},
		{"stdev", "plot(ta.stdev(close, 20))", "out := ta.stdev(close, 20)"},
	}
	bars := testBars(300)
	for _, c := range cases {
		plain := "indicator(\"p\")\n" + c.plain
		inside := "indicator(\"i\")\nvar float out = na\nif barstate.islast\n    " + c.inside + "\nplot(out)"
		want := plotAt(t, plain, bars, 0)
		if got := plotAt(t, inside, bars, 0); !near(got, want) {
			t.Errorf("%s in an if is %v, outside it %v", c.name, got, want)
		}
	}
}

// The tuple functions read the same way inside a block.
func TestTupleInABlock(t *testing.T) {
	bars := testBars(300)
	plain := `indicator("p")
[b, u, l] = ta.bb(close, 20, 2)
plot(b)
plot(u)`
	inside := `indicator("i")
var float mid = na
var float top = na
if barstate.islast
    [b, u, l] = ta.bb(close, 20, 2)
    mid := b
    top := u
plot(mid)
plot(top)`
	for j := 0; j < 2; j++ {
		want := plotAt(t, plain, bars, j)
		if got := plotAt(t, inside, bars, j); !near(got, want) {
			t.Errorf("plot %d in an if is %v, outside it %v", j, got, want)
		}
	}
}

// The real script that writes its table on the last bar, where a hole would
// show as NaN: every cell it sets has a number.
func TestStatsTableHasNumbers(t *testing.T) {
	bars := testBars(300)
	src := `indicator("统计表")
var table stats = table.new(position.top_right, 2, 4, border_width = 1)
atr = ta.atr(14)
atrPercent = atr / close * 100
rangePercent = (ta.highest(high, 20) - ta.lowest(low, 20)) / close * 100
volumeRatio = volume / ta.sma(volume, 20)
if barstate.islast
    table.cell(stats, 0, 0, "指标", bgcolor = color.gray)
    table.cell(stats, 1, 0, "数值", bgcolor = color.gray)
    table.cell(stats, 0, 1, "ATR%")
    table.cell(stats, 1, 1, str.tostring(atrPercent, "#.00") + "%")
    table.cell(stats, 0, 2, "区间%")
    table.cell(stats, 1, 2, str.tostring(rangePercent, "#.00") + "%")
    table.cell(stats, 0, 3, "量比")
    table.cell(stats, 1, 3, str.tostring(volumeRatio, "#.00") + "x")
plot(close)`
	_, m := run(t, src, bars)
	for k, c := range m.Tables()[0].Cells {
		if c.Text == "" || c.Text == "NaN" || c.Text == "NaN%" || c.Text == "NaNx" {
			t.Errorf("cell %d is %q", k, c.Text)
		}
	}
	if math.IsNaN(m.Plots[0][len(bars)-1]) {
		t.Error("close is na")
	}
}
