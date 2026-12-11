package pine

import (
	"math"
	"testing"

	"candle/market"
)

// The strategy.risk.* calls state a rule that the fill path enforces: an
// order that breaks it is not filled, and live trading cannot mirror it.
func TestStrategyRiskRules(t *testing.T) {
	day := func(d, hour int, o, c float64) market.Bar {
		return market.Bar{T: int64(d)*86400000 + int64(hour)*3600000, O: o, H: o + 2, L: o - 2, C: c, V: 100}
	}
	bars := []market.Bar{
		day(0, 0, 100, 100), day(0, 1, 100, 102), day(0, 2, 102, 102), day(0, 3, 102, 104),
		day(0, 4, 104, 104), day(0, 5, 104, 106),
		day(1, 0, 106, 106), day(1, 1, 106, 108), day(1, 2, 108, 108),
	}

	const head = `//@version=6
strategy("Risk", overlay = true, initial_capital = 10000, default_qty_type = strategy.fixed, default_qty_value = 10)
`

	cases := []struct {
		name  string
		rule  string
		entry string
		size  float64
	}{
		{"max_position_size 5 caps a 10-contract entry", "strategy.risk.max_position_size(5)", `strategy.entry("L", strategy.long)`, 0},
		{"max_position_size 20 allows 10", "strategy.risk.max_position_size(20)", `strategy.entry("L", strategy.long)`, 10},
		{"allow_entry_in long blocks short", "strategy.risk.allow_entry_in(strategy.direction.long)", `strategy.entry("S", strategy.short)`, 0},
		{"allow_entry_in long allows long", "strategy.risk.allow_entry_in(strategy.direction.long)", `strategy.entry("L", strategy.long)`, 10},
		{"one fill a day", "strategy.risk.max_intraday_filled_orders(1)", `strategy.entry("L", strategy.long)`, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := head + tc.rule + `
if bar_index == 1 or bar_index == 3
    ` + tc.entry + `
plot(strategy.position_size)
`
			_, m := run(t, src, bars)
			if m.Strategy == nil {
				t.Fatal("no strategy state")
			}
			want := float64(m.Strategy.PosSide) * m.Strategy.PosSize
			if want != tc.size {
				t.Fatalf("final position %v, want %v", want, tc.size)
			}
		})
	}
}

func TestStrategyRiskIntradayCount(t *testing.T) {
	day := func(d, hour int, o, c float64) market.Bar {
		return market.Bar{T: int64(d)*86400000 + int64(hour)*3600000, O: o, H: o + 2, L: o - 2, C: c, V: 100}
	}
	bars := []market.Bar{day(0, 0, 100, 100), day(0, 1, 100, 102), day(0, 2, 102, 102),
		day(0, 3, 102, 104), day(0, 4, 104, 104), day(0, 5, 104, 106)}
	const src = `//@version=6
strategy("Risk count", overlay = true, initial_capital = 10000, default_qty_type = strategy.fixed, default_qty_value = 10)
strategy.risk.max_intraday_filled_orders(1)
if bar_index == 1 or bar_index == 3
    strategy.entry("L", strategy.long)
plot(strategy.position_size)
`
	_, m := run(t, src, bars)
	// Two orders on the same day, only the first may fill.
	checkPlot(t, m, 0, 0, 0, 10, 10, 10, 10)
}

func TestStrategyPercentAndOpenTrades(t *testing.T) {
	bars := []market.Bar{bar(0, 100, 101, 99, 100), bar(1, 100, 102, 100, 102),
		bar(2, 102, 113, 102, 112), bar(3, 112, 113, 107, 108), bar(4, 108, 109, 103, 104)}
	const src = `//@version=6
strategy("Stats", overlay = true, initial_capital = 10000, default_qty_type = strategy.fixed, default_qty_value = 10)
if bar_index == 1
    strategy.entry("L", strategy.long)
plot(strategy.opentrades)
plot(strategy.opentrades.size(0))
plot(strategy.opentrades.entry_price(0))
plot(strategy.opentrades.profit(0))
plot(strategy.max_contracts_held_long)
plot(strategy.netprofit_percent)
plot(strategy.position_entry_name == "L" ? 1 : 0)
`
	_, m := run(t, src, bars)
	checkPlot(t, m, 0, 0, 0, 1, 1, 1)
	checkPlot(t, m, 1, na, na, 10, 10, 10)
	checkPlot(t, m, 2, na, na, 102, 102, 102)
	if math.IsNaN(m.Plots[3][2]) || m.Plots[3][2] <= 0 {
		t.Fatalf("open profit %v", m.Plots[3])
	}
	checkPlot(t, m, 4, 0, 0, 0, 10, 10)
	checkPlot(t, m, 6, 0, 0, 1, 1, 1)
}

func TestStrategyRiskDirectionCleared(t *testing.T) {
	bars := []market.Bar{bar(0, 100, 102, 99, 100), bar(1, 100, 102, 100, 102),
		bar(2, 102, 104, 101, 102), bar(3, 102, 104, 101, 103)}
	const src = `//@version=6
strategy("Risk dir", overlay = true, initial_capital = 10000, default_qty_type = strategy.fixed, default_qty_value = 10)
strategy.risk.allow_entry_in(strategy.direction.long)
strategy.risk.allow_entry_in(strategy.direction.all)
if bar_index == 1
    strategy.entry("S", strategy.short)
plot(strategy.position_size)
`
	_, m := run(t, src, bars)
	if m.Strategy == nil || m.Strategy.PosSide != -1 {
		t.Fatalf("position %+v", m.Strategy)
	}
}
