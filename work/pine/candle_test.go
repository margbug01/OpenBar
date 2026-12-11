package pine

import (
	"testing"

	"candle/market"
)

// plotcandle and plotbar give four series and three colors, drawn as a
// group rather than as lines. The script still analyzes them as numbers.
func TestPlotCandle(t *testing.T) {
	const src = `//@version=6
indicator("Candles")
plotcandle(open, high, low, close, "OHLC", color.green, color.gray, bordercolor = color.green)
plotbar(open, high, low, close, "Bar", color.blue)
plot(close)
`
	s, m := run(t, src, []market.Bar{
		{T: 1, O: 1, H: 3, L: 0.5, C: 2, V: 1},
		{T: 2, O: 2, H: 4, L: 1.5, C: 3, V: 1},
	})
	if len(s.Candles) != 2 || len(s.Warnings) != 0 {
		t.Fatalf("candles %d, warnings %v", len(s.Candles), s.Warnings)
	}
	if s.Candles[0].Bar || !s.Candles[1].Bar {
		t.Fatalf("kinds %+v", s.Candles)
	}
	// seven plot slots per group, then the ordinary plot
	if len(s.Plots) != 15 {
		t.Fatalf("plots %d", len(s.Plots))
	}
	if s.Plots[0].Candle != 1 || s.Plots[7].Candle != 2 || s.Plots[14].Candle != 0 {
		t.Fatalf("plot markers %+v", s.Plots)
	}
	cl := s.Candles[0]
	if m.Plots[cl.Open][0] != 1 || m.Plots[cl.High][0] != 3 || m.Plots[cl.Low][0] != 0.5 || m.Plots[cl.Close][0] != 2 {
		t.Fatalf("ohlc %v %v %v %v", m.Plots[cl.Open], m.Plots[cl.High], m.Plots[cl.Low], m.Plots[cl.Close])
	}
	if m.PlotColors[cl.Wick][0] != float64(colors["gray"]) {
		t.Fatalf("wick color %v", m.PlotColors[cl.Wick][0])
	}
	checkPlot(t, m, 14, 2, 3)
}
