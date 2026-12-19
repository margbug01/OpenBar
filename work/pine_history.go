package main

import (
	"candle/pine"
	"sort"
)

const maxPineHistoryPages = 20

func (c *cell) resetPineHistory() {
	c.pineHistoryFrom, c.pineHistoryPages, c.pineHistoryStopped = 0, 0, false
}

func (a *application) pineHistoryError() bool {
	bars, _ := a.displayBars()
	for _, ind := range a.indicators {
		k, ok := kindOf(ind.Kind)
		s := a.series[ind.ID]
		if !ok || k.script == nil || k.script.IsStrategy || s == nil || s.vm == nil {
			continue
		}
		if err, ok := s.vm.Err.(*pine.RunError); ok && err.ArrayIndexOutOfBounds && err.Bar == len(bars)-1 {
			return true
		}
	}
	return false
}

func (a *application) recoverPineHistory() {
	if a.replay.active || a.set.Chart.Type == "renko" || a.loading || a.older || len(a.bars) == 0 || a.ctx.Err() != nil || a.pineHistoryStopped || !a.pineHistoryError() {
		return
	}
	before := a.bars[0].T
	if a.pineHistoryFrom == before {
		return
	}
	if a.pineHistoryPages >= maxPineHistoryPages {
		a.pineHistoryStopped = true
		return
	}
	a.pineHistoryFrom, a.older = before, true
	c, ctx, gen, sym, iv, feed := a.cell, a.ctx, a.gen, a.symbol, intradayOf(a.interval), a.barFeed(a.symbol)
	a.spawn(func() {
		got, err := feed.Klines(ctx, sym, iv, before-1, fullPageBars)
		a.postStream(sym, c, func() {
			if gen != c.gen {
				return
			}
			a.on(c, func() {
				a.older = false
				a.pineHistoryPages++
				if ctx.Err() != nil || a.replay.active || a.set.Chart.Type == "renko" || len(a.bars) == 0 || a.bars[0].T != before {
					return
				}
				if err != nil || len(got) < fullPageBars {
					a.pineHistoryStopped = true
				}
				if err != nil {
					return
				}
				got = got[:sort.Search(len(got), func(i int) bool { return got[i].T >= before })]
				if len(got) == 0 {
					a.pineHistoryStopped = true
					return
				}
				a.olderCame(got, nil)
				a.refreshIndicator()
			})
		})
	})
}
