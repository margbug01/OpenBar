package pine

import (
	"math"
	"testing"

	"candle/market"
)

// request.security on the chart's market at a longer bar size gives each
// bar the values of the day it is in, as TradingView does on bars past:
// with lookahead the day's last, without it the day before's until the
// day's last bar.
func TestSecurityLongerBars(t *testing.T) {
	cs := make([]float64, 48) // two days of hours, closing 0 to 47
	for i := range cs {
		cs[i] = float64(i)
	}
	_, m := run(t, `//@version=5
indicator("x")
len = input.int(2)
[o, c] = request.security(syminfo.tickerid, "D", [open, close], lookahead = barmerge.lookahead_on)
plot(o)
plot(c)
plot(request.security(syminfo.tickerid, "D", close[1], lookahead = barmerge.lookahead_on))
plot(request.security(syminfo.tickerid, "D", close))
plot(request.security(syminfo.tickerid, "D", ta.sma(close, len), lookahead = barmerge.lookahead_on))
daily(string tf) => request.security(syminfo.tickerid, tf, high, lookahead = barmerge.lookahead_on)
plot(daily("D"))
`, closes(cs...))
	for _, c := range []struct {
		bar  int
		want []float64 // by plot
	}{
		{0, []float64{0, 23, na, na, na, 24}},
		{22, []float64{0, 23, na, na, na, 24}},
		{23, []float64{0, 23, na, 23, na, 24}},
		{24, []float64{24, 47, 23, 23, 35, 48}},
		{47, []float64{24, 47, 23, 47, 35, 48}},
	} {
		for j, w := range c.want {
			if got := m.Plots[j][c.bar]; !near(got, w) {
				t.Errorf("bar %d, plot %d: %v, want %v", c.bar, j, got, w)
			}
		}
	}
}

// Cross-symbol requests compile with a warning and fall back to the chart's
// data, rather than refusing to compile. The other request namespaces are
// accepted but read as na. security_lower_tf gives an array of chart values.
func TestRequestFallbacks(t *testing.T) {
	const src = `//@version=6
indicator("Requests")
x = request.security("AAPL", "60", close)
plot(x)
plot(request.dividends("AAPL"))
plot(request.earnings("AAPL"))
plot(request.economic("US", "CPI", "2024-01-01"))
plot(request.financial("AAPL", "quarter", "net_income"))
plot(request.quandl("FRED", "GDP"))
plot(request.seed("AAPL"))
plot(request.splits("AAPL"))
plot(request.currency_rate("USD", "EUR"))
low = request.security_lower_tf("", "5", close)
plot(array.size(low))
`
	s, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Warnings) == 0 {
		t.Fatal("expected warnings for the missing feeds")
	}
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, 1, 2, 3) // the chart's own close
	checkPlot(t, m, 9, 1, 1, 1) // one chart bar in the lower-tf array
}

// ta.iii is a no-argument series variable as TradingView defines it, while
// the older windowed call keeps working.
func TestTaiiiVariable(t *testing.T) {
	const src = `//@version=6
indicator("III")
plot(ta.iii)
plot(ta.iii(close, 1))
`
	s, m := run(t, src, []market.Bar{
		{T: 1, O: 1, H: 3, L: 1, C: 2.5, V: 10},
		{T: 2, O: 2, H: 4, L: 2, C: 2.5, V: 20},
	})
	if len(s.Warnings) != 0 {
		t.Fatalf("warnings %v", s.Warnings)
	}
	// (2*2.5 - 3 - 1)/(3-1)*10 = 5; (2*2.5 - 4 - 2)/(4-2)*20 = -10
	checkPlot(t, m, 0, 5, -10)
	if math.IsNaN(m.Plots[1][0]) {
		t.Fatal("the windowed call should still work")
	}
}
