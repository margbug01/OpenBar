package pine

// The rest of strategy's read-only series and the order function. The
// backtest already keeps every number here; these expose it to Pine.

import (
	"math"
	"strings"
)

func init() {
	builtinFuncs["strategy.default_entry_qty"] = &bfn{params: []string{"fill_price"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if err := need(x, a, []string{"fill_price"}, "fill_price"); err != nil {
			return cx{}, err
		}
		price := a[0]
		return numX(func(m *Machine) float64 { return m.strat.defaultQty(price.f(m)) }), nil
	}}
	// No exchange rates are in hand, so an amount comes back as it went in:
	// right while the account and the symbol share a currency.
	for _, fn := range []string{"strategy.convert_to_account", "strategy.convert_to_symbol"} {
		builtinFuncs[fn] = &bfn{params: []string{"qty"}, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
			if err := need(x, a, []string{"qty"}, "qty"); err != nil {
				return cx{}, err
			}
			return a[0], nil
		}}
	}
	builtinFuncs["strategy.order"] = &bfn{
		params: []string{"id", "direction", "qty", "limit", "stop", "oca_name", "oca_type", "comment",
			"alert_message", "disable_alert", "when"},
		compile: compileStrategyOrder,
	}
	for k, v := range map[string]string{
		"risk.none": "none", "risk.per_order": "per_order", "risk.per_fill": "per_fill",
		"risk.percent_of_equity": "percent_of_equity", "risk.cash": "cash",
		"risk.direction.long": "long", "risk.direction.short": "short", "risk.direction.all": "all",
	} {
		val := v
		builtinVars[k] = func(*compiler) cx { return strX(val) }
	}
	for rule, params := range map[string][]string{
		"allow_entry_in":              {"value"},
		"max_position_size":           {"contracts"},
		"max_drawdown":                {"value", "type"},
		"max_intraday_loss":           {"value", "type"},
		"max_intraday_filled_orders":  {"count"},
		"max_cons_loss_days":          {"count"},
	} {
		r, p := rule, params
		builtinFuncs["strategy.risk."+r] = &bfn{params: p, compile: compileRiskRule(r)}
	}

	num := func(f func(*strategyState, *Machine) float64) func(*compiler) cx {
		return func(*compiler) cx {
			return numX(func(m *Machine) float64 {
				if m.strat == nil {
					return 0
				}
				return f(m.strat, m)
			})
		}
	}
	builtinVars["strategy.max_drawdown"] = num(func(st *strategyState, m *Machine) float64 {
		return st.maxDD
	})
	builtinVars["strategy.max_runup"] = num(func(st *strategyState, m *Machine) float64 {
		return st.maxRunup
	})
	builtinVars["strategy.avg_trade"] = num(func(st *strategyState, m *Machine) float64 {
		return tradeStat(st, "avg_trade")
	})
	builtinVars["strategy.avg_win_trade"] = num(func(st *strategyState, m *Machine) float64 {
		return tradeStat(st, "avg_win")
	})
	builtinVars["strategy.avg_loss_trade"] = num(func(st *strategyState, m *Machine) float64 {
		return tradeStat(st, "avg_loss")
	})
	// A trade that neither won nor lost: TradingView's even trades.
	builtinVars["strategy.eventrades"] = num(func(st *strategyState, _ *Machine) float64 {
		return float64(len(st.trades) - st.winningTrades - st.losingTrades)
	})
	// TradingView's names for the two averages.
	builtinVars["strategy.avg_winning_trade"] = builtinVars["strategy.avg_win_trade"]
	builtinVars["strategy.avg_losing_trade"] = builtinVars["strategy.avg_loss_trade"]
	builtinVars["strategy.percent_profitable"] = num(func(st *strategyState, m *Machine) float64 {
		n := st.winningTrades + st.losingTrades
		if n == 0 {
			return 0
		}
		return 100 * float64(st.winningTrades) / float64(n)
	})
	builtinVars["strategy.winrate"] = num(func(st *strategyState, m *Machine) float64 {
		n := st.winningTrades + st.losingTrades
		if n == 0 {
			return 0
		}
		return 100 * float64(st.winningTrades) / float64(n)
	})
	builtinVars["strategy.profit_factor"] = num(func(st *strategyState, m *Machine) float64 {
		if st.grossLoss == 0 {
			return nan
		}
		return st.grossProfit / st.grossLoss
	})
	builtinVars["strategy.total_trades"] = num(func(st *strategyState, m *Machine) float64 {
		return float64(len(st.trades))
	})
	builtinVars["strategy.net_profit"] = builtinVars["strategy.netprofit"]
	builtinVars["strategy.gross_profit"] = builtinVars["strategy.grossprofit"]
	builtinVars["strategy.gross_loss"] = builtinVars["strategy.grossloss"]
	builtinVars["strategy.equity"] = builtinVars["strategy.equity"] // keep the existing series

	// The percent forms of the same statistics, and the open trades.
	builtinVars["strategy.netprofit_percent"] = num(func(st *strategyState, m *Machine) float64 {
		return 100 * (markEquity(st, m) - st.cfg.InitialCapital) / st.cfg.InitialCapital
	})
	builtinVars["strategy.grossprofit_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return 100 * st.grossProfit / st.cfg.InitialCapital
	})
	builtinVars["strategy.grossloss_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return 100 * st.grossLoss / st.cfg.InitialCapital
	})
	builtinVars["strategy.max_drawdown_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return st.maxDDPct
	})
	builtinVars["strategy.max_runup_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		if st.troughEquity <= 0 {
			return 0
		}
		return 100 * st.maxRunup / st.troughEquity
	})
	builtinVars["strategy.openprofit_percent"] = num(func(st *strategyState, m *Machine) float64 {
		return 100 * st.openProfit(stratMark(st, m)) / st.cfg.InitialCapital
	})
	builtinVars["strategy.avg_trade_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return tradePercent(st, "avg")
	})
	builtinVars["strategy.avg_winning_trade_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return tradePercent(st, "win")
	})
	builtinVars["strategy.avg_losing_trade_percent"] = num(func(st *strategyState, _ *Machine) float64 {
		return tradePercent(st, "loss")
	})
	builtinVars["strategy.position_entry_name"] = func(*compiler) cx {
		return cx{k: kStr, s: func(m *Machine) string {
			if m.strat == nil {
				return ""
			}
			return m.strat.posEntryID
		}}
	}
	builtinVars["strategy.account_currency"] = func(*compiler) cx { return strX("") }
	builtinVars["strategy.closedtrades.first_index"] = num(func(*strategyState, *Machine) float64 { return 0 })
	builtinVars["strategy.margin_liquidation_price"] = num(func(st *strategyState, m *Machine) float64 {
		if st == nil || st.posQty == 0 {
			return nan
		}
		return markEquity(st, m) - st.posQty*stratMark(st, m)
	})
	builtinVars["strategy.max_contracts_held_all"] = num(func(st *strategyState, _ *Machine) float64 {
		return max(st.maxLong, st.maxShort)
	})
	builtinVars["strategy.max_contracts_held_long"] = num(func(st *strategyState, _ *Machine) float64 {
		return st.maxLong
	})
	builtinVars["strategy.max_contracts_held_short"] = num(func(st *strategyState, _ *Machine) float64 {
		return st.maxShort
	})

	builtinVars["strategy.opentrades"] = func(*compiler) cx {
		out := numX(func(m *Machine) float64 {
			if m.strat == nil {
				return 0
			}
			return float64(len(m.strat.lots))
		})
		out.obj = objCTradesOpen
		return out
	}
	objMethods[objCTradesOpen] = map[string]objMethod{}
	for _, attr := range []string{"size", "entry_price", "entry_bar", "entry_bar_index", "entry_time", "profit", "profit_percent"} {
		a := attr
		objMethods[objCTradesOpen][a] = objMethod{params: []string{"id", "index"}, build: func(_ *compiler, o objArgs, _ bool) cx {
			idx := o.num("index", 0)
			return numX(func(m *Machine) float64 {
				if m.strat == nil {
					return nan
				}
				i := int(math.Round(idx(m)))
				if math.IsNaN(idx(m)) || i < 0 || i >= len(m.strat.lots) {
					return nan
				}
				lot := m.strat.lots[i]
				return openTradeValue(m, lot, a)
			})
		}}
	}
	objMethods[objCTradesOpen]["entry_id"] = objMethod{params: []string{"id", "index"}, build: func(_ *compiler, o objArgs, _ bool) cx {
		idx := o.num("index", 0)
		return cx{k: kStr, s: func(m *Machine) string {
			if m.strat == nil {
				return ""
			}
			i := int(math.Round(idx(m)))
			if math.IsNaN(idx(m)) || i < 0 || i >= len(m.strat.lots) {
				return ""
			}
			return m.strat.lots[i].entryID
		}}
	}}

	// closedtrades.attr(i) reads trade i counting back from the newest.
	objMethods[objCTrades] = map[string]objMethod{}
	for _, key := range closedTradeAttrs {
		attr := key
		objMethods[objCTrades][attr] = objMethod{params: []string{"id", "index"}, build: func(_ *compiler, o objArgs, _ bool) cx {
			idx := o.num("index", 0)
			return numX(func(m *Machine) float64 {
				if m.strat == nil || len(m.strat.trades) == 0 {
					return naFor(attr)
				}
				i := int(math.Round(idx(m)))
				if math.IsNaN(idx(m)) || i < 0 || i >= len(m.strat.trades) {
					return naFor(attr)
				}
				t := m.strat.trades[len(m.strat.trades)-1-i]
				return closedTradeValue(t, attr)
			})
		}}
	}
}

// compileRiskRule registers the value of a strategy.risk.* call on the
// strategy state. The rule holds until another call replaces it, so a rule
// stated at the top of a script applies to every later bar.
func compileRiskRule(rule string) func(*compiler, []cx, *callX) (cx, error) {
	return func(c *compiler, a []cx, x *callX) (cx, error) {
		at := func(i int) cx {
			if i >= len(a) {
				return cx{k: kMissing}
			}
			return a[i]
		}
		numArg := func(i int) func(*Machine) float64 {
			v := at(i)
			if !given(v) {
				return func(*Machine) float64 { return nan }
			}
			return v.f
		}
		textArg := func(i int) func(*Machine) string {
			v := at(i)
			if !given(v) || v.k != kStr {
				return func(*Machine) string { return "" }
			}
			return v.s
		}
		value, kind, first := numArg(0), textArg(1), numArg(0)
		return voidX(func(m *Machine) {
			st := m.strat
			if st == nil {
				return
			}
			switch rule {
			case "allow_entry_in":
				switch textArg(0)(m) {
				case "long":
					st.riskDir = 1
				case "short":
					st.riskDir = -1
				default:
					st.riskDir = 0
				}
			case "max_position_size":
				if v := first(m); v > 0 {
					st.riskMaxPos = v
				}
			case "max_drawdown", "max_intraday_loss":
				if v := value(m); v >= 0 {
					lim := riskLimit{value: v}
					if strings.Contains(kind(m), "percent") {
						lim.percent = true
					}
					if rule == "max_drawdown" {
						st.riskMaxDD = lim
					} else {
						st.riskDayLoss = lim
					}
				}
			case "max_intraday_filled_orders":
				if v := first(m); v >= 0 {
					st.riskDayFills = int(math.Round(v))
				}
			case "max_cons_loss_days":
				if v := first(m); v >= 0 {
					st.riskLossDays = int(math.Round(v))
				}
			}
		}), nil
	}
}

const (
	objCTrades     = "$closedtrades"
	objCTradesOpen = "$opentrades"
)

// stratMark is the price to mark open trades at on the bar being run.
func stratMark(st *strategyState, m *Machine) float64 {
	if m != nil && m.i < len(m.bars) {
		return m.bars[m.i].C
	}
	return 0
}

func markEquity(st *strategyState, m *Machine) float64 {
	return st.equity(stratMark(st, m))
}

func tradePercent(st *strategyState, what string) float64 {
	var vals []float64
	for _, t := range st.trades {
		switch what {
		case "win":
			if t.ReturnPct > 0 {
				vals = append(vals, t.ReturnPct)
			}
		case "loss":
			if t.ReturnPct < 0 {
				vals = append(vals, t.ReturnPct)
			}
		default:
			vals = append(vals, t.ReturnPct)
		}
	}
	if len(vals) == 0 {
		return nan
	}
	s := 0.0
	for _, v := range vals {
		s += v
	}
	return s / float64(len(vals))
}

func openTradeValue(m *Machine, lot strategyLot, attr string) float64 {
	switch attr {
	case "size":
		return lot.qty
	case "entry_price":
		return lot.entryPrice
	case "entry_bar", "entry_bar_index":
		return float64(lot.entryBar)
	case "entry_time":
		return float64(lot.entryTime)
	case "profit":
		return m.strat.openProfit(stratMark(m.strat, m))
	case "profit_percent":
		return 100 * m.strat.openProfit(stratMark(m.strat, m)) / max(m.strat.cfg.InitialCapital, 1)
	}
	return nan
}

var closedTradeAttrs = []string{"size", "entry_price", "exit_price", "entry_bar", "exit_bar",
	"entry_time", "exit_time", "profit", "profit_pct", "fee", "cum_equity", "entry_id", "exit_id"}

func naFor(attr string) float64 {
	if attr == "entry_bar" || attr == "exit_bar" || attr == "entry_price" || attr == "exit_price" ||
		attr == "entry_time" || attr == "exit_time" {
		return nan
	}
	return 0
}

func closedTradeValue(t StrategyTrade, attr string) float64 {
	switch attr {
	case "size":
		return t.Qty
	case "entry_price":
		return t.Entry
	case "exit_price":
		return t.Exit
	case "entry_bar":
		return float64(t.EntryBar)
	case "exit_bar":
		return float64(t.ExitBar)
	case "entry_time":
		return float64(t.EntryTime)
	case "exit_time":
		return float64(t.ExitTime)
	case "profit":
		return t.PnL
	case "profit_pct":
		return t.ReturnPct
	case "fee":
		return t.Fee
	case "cum_equity":
		return t.CumEquity
	}
	return 0
}

// tradeStat works out an average from the trades already completed.
func tradeStat(st *strategyState, what string) float64 {
	n := len(st.trades)
	if n == 0 {
		return nan
	}
	switch what {
	case "avg_trade":
		s := 0.0
		for _, t := range st.trades {
			s += t.PnL
		}
		return s / float64(n)
	case "avg_win":
		if st.winningTrades == 0 {
			return nan
		}
		s := 0.0
		for _, t := range st.trades {
			if t.PnL > 0 {
				s += t.PnL
			}
		}
		return s / float64(st.winningTrades)
	case "avg_loss":
		if st.losingTrades == 0 {
			return nan
		}
		s := 0.0
		for _, t := range st.trades {
			if t.PnL < 0 {
				s += t.PnL
			}
		}
		return s / float64(st.losingTrades)
	}
	return nan
}

func compileStrategyOrder(c *compiler, a []cx, x *callX) (cx, error) {
	if !given(a[0]) || a[0].k != kStr {
		return cx{}, errAt(x.t, "%s 少了参数 %s", x.fn, "id")
	}
	if !given(a[1]) || a[1].k != kFloat {
		return cx{}, errAt(x.t, "%s 少了参数 %s", x.fn, "direction")
	}
	qtyF, err := optNumArg(a[2], x.fn, "qty")
	if err != nil {
		return cx{}, err
	}
	limitF, err := optNumArg(a[3], x.fn, "limit")
	if err != nil {
		return cx{}, err
	}
	stopF, err := optNumArg(a[4], x.fn, "stop")
	if err != nil {
		return cx{}, err
	}
	commentS, err := optStrArg(a[7], x.fn, "comment")
	if err != nil {
		return cx{}, err
	}
	whenF, err := optWhenArg(a[10], x.fn)
	if err != nil {
		return cx{}, err
	}
	idS, dirF := a[0].s, a[1].f
	return cx{k: kVoid, f: func(m *Machine) float64 {
		if m.strat == nil || !whenF(m) {
			return nan
		}
		dir := dirF(m)
		side := 0
		if dir > 0 {
			side = 1
		} else if dir < 0 {
			side = -1
		}
		m.strat.queueEntry(idS(m), side, qtyF(m), limitF(m), stopF(m), commentS(m), m.i)
		return nan
	}}, nil
}
