package pine

import (
	"math"
	"testing"
)

// The names TradingView's v6 reference lists that the engine did not know
// before: plot's linestyle, the ticker chart types, the strategy currency
// conversions and even trades, and syminfo's fundamentals, which have no
// feed here and so read na.

func TestPlotLineStyle(t *testing.T) {
	s, _ := run(t, `indicator("x")
plot(close, linestyle = plot.linestyle_dashed)
plot(close, linestyle = plot.linestyle_dotted, linewidth = 2)
`, closes(1, 2))
	if s.Plots[0].LineStyle != LineDashed || s.Plots[1].LineStyle != LineDotted {
		t.Fatalf("line styles %d %d", s.Plots[0].LineStyle, s.Plots[1].LineStyle)
	}
	// It must be fixed, as every other plot argument that names a style is.
	if _, err := Compile(`//@version=6
indicator("x")
plot(close, linestyle = close)
`); err == nil {
		t.Fatal("a plot took a series linestyle")
	}
}

func TestTickerChartTypes(t *testing.T) {
	for _, call := range []string{
		"ticker.kagi(syminfo.tickerid)",
		"ticker.linebreak(syminfo.tickerid)",
		"ticker.renko(syminfo.tickerid, \"ATR\", 10)",
		"ticker.pointfigure(syminfo.tickerid, hl2, \"ATR\", 10, 1)",
		"ticker.inherit(syminfo.tickerid, syminfo.ticker)",
	} {
		if _, err := Compile("//@version=6\nindicator(\"x\")\nt = " + call + "\nplot(1)\n"); err != nil {
			t.Fatalf("%s: %v", call, err)
		}
	}
}

func TestStrategyCurrencyAndDefaultQty(t *testing.T) {
	s, m := run(t, `strategy("s", initial_capital = 10000, default_qty_type = strategy.percent_of_equity, default_qty_value = 100)
plot(strategy.default_entry_qty(close))
plot(strategy.convert_to_account(close))
plot(strategy.convert_to_symbol(close))
plot(strategy.eventrades)
`, closes(2, 2, 2))
	if got := m.Plots[0][0]; !near(got, 5000) {
		t.Fatalf("default qty %v, want 5000", got)
	}
	// No exchange rates here: an amount comes back as it went in.
	if got := m.Plots[1][0]; !near(got, 2) || !near(m.Plots[2][0], 2) {
		t.Fatalf("conversions %v %v", m.Plots[1][0], m.Plots[2][0])
	}
	if got := m.Plots[3][0]; got != 0 || len(s.Plots) != 4 {
		t.Fatalf("even trades %v in %d plots", got, len(s.Plots))
	}
}

func TestSyminfoFundamentalsReadNA(t *testing.T) {
	_, m := run(t, `indicator("x")
plot(syminfo.employees)
plot(currency.BTC)
plot(syminfo.main_tickerid == syminfo.tickerid ? 1 : 0)
`, closes(1))
	if !math.IsNaN(m.Plots[0][0]) {
		t.Fatalf("employees %v", m.Plots[0][0])
	}
	if got := m.Plots[1][0]; got != 0x787b86ff {
		t.Fatalf("currency.BTC %#x", int64(got))
	}
	if got := m.Plots[2][0]; got != 1 {
		t.Fatalf("main_tickerid %v", got)
	}
}

// A misspelt strategy name is an error, as TradingView's; it was na before.
func TestUnknownStrategyNameIsAnError(t *testing.T) {
	if _, err := Compile("//@version=6\nstrategy(\"s\")\nplot(strategy.nope)\n"); err == nil {
		t.Fatal("strategy.nope compiled")
	}
}
