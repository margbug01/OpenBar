package pine

import (
	"testing"

	"candle/market"
)

// The levels of the period between anchors: Traditional's pivot and R1 of
// the first period, the second one opening where it closed.
func TestPivotPointLevels(t *testing.T) {
	const src = `//@version=6
indicator("Pivots")
anchor = bar_index == 0 or bar_index == 3
lv = ta.pivot_point_levels("Traditional", anchor)
plot(array.get(lv, 0))
plot(array.get(lv, 1))
plot(array.size(lv))
`
	bars := []market.Bar{
		{T: 1, O: 10, H: 12, L: 9, C: 11},
		{T: 2, O: 11, H: 14, L: 10, C: 13},
		{T: 3, O: 13, H: 15, L: 12, C: 14},
		{T: 4, O: 14, H: 16, L: 13, C: 15},
		{T: 5, O: 15, H: 17, L: 14, C: 16},
	}
	_, m := run(t, src, bars)
	// The first bar anchors with no period behind it and no previous close
	// to close one with, so its levels are na until the next anchor.
	want := (15.0 + 9.0 + 14.0) / 3
	checkPlot(t, m, 0, nan, nan, nan, want, want)
	checkPlot(t, m, 1, nan, nan, nan, 2*want-9, 2*want-9)
	checkPlot(t, m, 2, 11, 11, 11, 11, 11)
}

// Woodie weighs the open of the period that follows: no developing value.
func TestPivotPointLevelsWoodieDeveloping(t *testing.T) {
	const src = "//@version=6\nindicator(\"x\")\nlv = ta.pivot_point_levels(\"Woodie\", bar_index == 0, true)\nplot(array.get(lv, 0))\n"
	if _, err := Compile(src); err == nil {
		t.Fatal("Woodie with developing compiled")
	}
}

// A type it does not know is an error where it is written.
func TestPivotPointLevelsBadType(t *testing.T) {
	const src = "//@version=6\nindicator(\"x\")\nlv = ta.pivot_point_levels(\"Nope\", bar_index == 0)\nplot(array.get(lv, 0))\n"
	if _, err := Compile(src); err == nil {
		t.Fatal("an unknown pivot type compiled")
	}
}
