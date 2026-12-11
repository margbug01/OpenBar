package pine

// plotcandle and plotbar draw four series as a candle on each bar. OpenBar
// keeps their values in plot buffers, so the chart draws them like any other
// series: seven slots per call, the four OHLC values and three colors.

import (
	"fmt"
	"math"
)

// The arguments, in TradingView's order. plotbar has no wickcolor, so its
// indices for the later arguments are one less than plotcandle's.
var (
	candleParams = []string{"open", "high", "low", "close", "title", "color", "wickcolor",
		"editable", "show_last", "bordercolor", "display", "force_overlay"}
	barParams = []string{"open", "high", "low", "close", "title", "color",
		"editable", "show_last", "bordercolor", "display", "force_overlay"}
)

func compileCandle(bar bool) func(c *compiler, a []cx, x *callX) (cx, error) {
	return func(c *compiler, a []cx, x *callX) (cx, error) {
		// With no wickcolor, the args shift left from "editable" (index 7) on.
		at := func(i int) cx {
			if i >= 0 && i < len(a) {
				return a[i]
			}
			return cx{k: kMissing}
		}
		late := func(i int) cx {
			if bar {
				i--
			}
			return at(i)
		}
		group := len(c.s.Candles) + 1 // 0 is an ordinary plot
		first := len(c.s.Plots)
		title, _ := konstStr(at(4), "")
		if title == "" {
			title = "Candle"
			if c.hint != "" {
				title = c.hint
			}
		}
		col, firstCol, _ := colorArg(at(5), defaultPlotColor)
		wick := col // a plotbar's wick takes the body's color
		if !bar && given(at(6)) {
			wick, _, _ = colorArg(at(6), defaultPlotColor)
		}
		border := col
		if given(late(9)) {
			border, _, _ = colorArg(late(9), defaultPlotColor)
		}
		edit := truth(konstOr(late(7), 1))
		showLast := false
		if n, ok := konstNum(late(8), 0); ok {
			showLast = n >= 1
		}
		display, _ := konstNum(late(10), float64(displayAll))
		overlay := c.forced(late(11))
		key := fmt.Sprintf("plot:%d", first)
		// The four OHLC slots are one drawing, not four legend entries:
		// keep the pane bit, drop the status line and price scale bits.
		mask := int(display) & DisplayPane
		if given(late(10)) {
			if v, ok := konstNum(late(10), 0); ok {
				mask = int(v) & DisplayPane
			}
		}
		hidden := mask&DisplayPane == 0
		shown := func(m *Machine) {
			setKey(&m.Display, key, mask, mask != 0)
			if n, ok := konstNum(late(8), math.NaN()); ok {
				setKey(&m.ShowLast, key, int(n), n >= 1)
			}
		}

		cl := Candle{Title: title, Bar: bar, Open: first, High: first + 1, Low: first + 2,
			Close: first + 3, Body: first + 4, Wick: first + 5, Border: first + 6,
			Editable: edit, ShowLast: showLast, Display: int(display), ForceOverlay: overlay}
		c.s.Candles = append(c.s.Candles, cl)
		for i := 0; i < 7; i++ {
			c.s.Plots = append(c.s.Plots, Plot{Title: title, Color: firstCol, Candle: group, Hidden: hidden, ForceOverlay: overlay})
		}
		o, h, l, cl4 := at(0), at(1), at(2), at(3)
		return cx{k: kVoid, f: func(m *Machine) float64 {
			m.Plots[first][m.i] = o.f(m)
			m.Plots[first+1][m.i] = h.f(m)
			m.Plots[first+2][m.i] = l.f(m)
			m.Plots[first+3][m.i] = cl4.f(m)
			m.PlotColors[first+4][m.i] = col.f(m)
			m.PlotColors[first+5][m.i] = wick.f(m)
			m.PlotColors[first+6][m.i] = border.f(m)
			if m.i == 0 {
				shown(m)
			}
			return nan
		}}, nil
	}
}

// konstOr reads a constant, or def when it is absent or not fixed.
func konstOr(a cx, def float64) float64 {
	if v, ok := konstNum(a, def); ok {
		return v
	}
	return def
}

func init() {
	builtinFuncs["plotcandle"] = &bfn{params: candleParams, global: true, compile: compileCandle(false)}
	builtinFuncs["plotbar"] = &bfn{params: barParams, global: true, compile: compileCandle(true)}
}
