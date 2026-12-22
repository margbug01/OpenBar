package main

import (
	"cmp"
	"context"
	"os"
	"time"

	"candle/market"
)

// The MetaTrader 5 terminal's market data is read through mt5_bridge.py
// (tools/mt5_bridge), which runs on the same computer and answers on
// localhost. The bridge is at market.MT5DefaultBase unless OPENBAR_MT5_URL
// says otherwise. Nothing of the terminal's account is kept here: the bridge
// has the terminal's quotes and candles only.

// mt5Retry is how long after a failed load, the bridge not running yet, the
// next one waits.
const mt5RetryAfter = 15 * time.Second

// mt5Feed is the feed of the MT5: markets.
func (a *application) mt5Feed() market.MT5 {
	return market.MT5{Base: cmp.Or(os.Getenv("OPENBAR_MT5_URL"), market.MT5DefaultBase)}
}

// loadMT5 reads the terminal's symbols, for the search. While the bridge is
// not running it tries again every few seconds, so starting it after OpenBar
// is enough.
func (a *application) loadMT5() {
	if a.mt5List != nil || a.mt5Loading {
		return
	}
	feed := a.mt5Feed()
	a.mt5Loading = true
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		list, err := market.MT5List(ctx, feed)
		cancel()
		a.post(func() {
			a.mt5Loading = false
			if err != nil || len(list) == 0 {
				if !a.mt5Retry {
					a.mt5Retry = true
					time.AfterFunc(mt5RetryAfter, func() {
						a.post(func() {
							a.mt5Retry = false
							a.loadMT5()
						})
					})
				}
				return
			}
			byID := make(map[string]int, len(list))
			for i, in := range list {
				byID[in.ID] = i
			}
			a.mt5List, a.mt5ByID = list, byID
			a.searchGen++
			a.publishUI()
		})
	})
}
