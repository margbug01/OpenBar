package main

import "testing"

func TestIndicatorHoverEndsAfterLastButton(t *testing.T) {
	a := withIndicators("ma", "macd")
	for i := range a.indicators {
		a.indicators[i].NoStatusInputs = true
		a.indicators[i].NoStatusValues = true
	}
	tt := newTester(a, true)
	defer tt.Close()
	for _, name := range []string{"MA", "MACD"} {
		hoverRow(t, tt, name)
		row := findBounds(t, tt, name)
		del := findBounds(t, tt, "删除指标")
		if gap := row.X + row.W - (del.X + del.W); gap < 0 || gap >= del.W {
			t.Errorf("%s legend extends %g past the delete button", name, gap)
		}
		tt.MoveTo(testPoint(del.X+2*del.W, del.Y+del.H/2))
		tt.Frame()
		tt.Frame()
		if tt.HasText("指标设置") {
			t.Errorf("%s controls still visible over empty chart space", name)
		}
	}
}
