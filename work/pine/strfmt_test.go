package pine

import (
	"math"
	"testing"
)

// Numbers print as TradingView prints them: the shortest digits, ten at most
// after the point, an exponent from 1e21, and the decimals a pattern asks for.
func TestFormatNum(t *testing.T) {
	cases := []struct {
		x       float64
		pattern string
		want    string
	}{
		{2, "", "2"},
		{math.Copysign(0, -1), "", "0"},
		{math.Copysign(0, -1), "#.00", "0.00"},
		{1.5, "", "1.5"},
		{0.12345678912, "", "0.1234567891"},
		{1.5e-10, "", "0.0000000001"},
		{1e21, "", "1E21"},
		{4, "#.00", "4.00"},
		{4, "0.00", "4.00"},
		{4.1, "#.##", "4.1"},
		{4.1234, "#.##", "4.12"},
		{1.66, "format.percent", "1.66%"},
		{999999.9, "format.volume", "1000K"},
		{1e15, "format.volume", "1000T"},
		{12345, "format.volume", "12.345K"},
		{999, "format.volume", "999"},
		{1.234, "format.mintick", "1.23"},
		{4.006, "format.mintick", "4.01"},
	}
	for _, c := range cases {
		if got := formatNum(c.x, c.pattern, 0.01); got != c.want {
			t.Errorf("formatNum(%v, %q) = %q, want %q", c.x, c.pattern, got, c.want)
		}
	}
}

// A number in a table and in str.format comes out the same way.
func TestStrFormatNumbers(t *testing.T) {
	_, m := run(t, `indicator("f")
var table tb = table.new(position.top_right, 1, 3)
if barstate.islast
    table.cell(tb, 0, 0, str.tostring(1.5, "format.percent"))
    table.cell(tb, 0, 1, str.tostring(12345, "format.volume"))
    table.cell(tb, 0, 2, str.format("{0,number,#.##}|{1}", 4.1234, 7))
plot(close)`, closes(1, 2, 3))
	cells := m.Tables()[0].Cells
	for i, w := range []string{"1.50%", "12.345K", "4.12|7"} {
		if got := cells[i].Text; got != w {
			t.Errorf("cell %d is %q, want %q", i, got, w)
		}
	}
}
