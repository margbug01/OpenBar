package main

import (
	"slices"
	"testing"

	"candle/market"
)

func TestCnFutureRouting(t *testing.T) {
	a := newApplication(defaultSettings(), "", market.Binance{}, func(func()) {})
	if sectionOf("SHFE:au") != "futures" || sectionOf("CFFEX:IF2506") != "futures" {
		t.Fatal("sectionOf")
	}
	if _, ok := a.feedOf("SHFE:au").(*market.TqSdk); !ok {
		t.Fatalf("default feed want TqSdk, got %T", a.feedOf("SHFE:au"))
	}
	a.set.CnFuturesSource = "ctp"
	if _, ok := a.feedOf("SHFE:au2506").(*market.CTP); !ok {
		t.Fatalf("ctp source want CTP, got %T", a.feedOf("SHFE:au2506"))
	}
	got := byFeed([]string{"SHFE:au", "CME:NQ", "BTCUSDT"})
	if len(got) != 3 {
		t.Fatalf("byFeed groups: %v", got)
	}
	if venue("SHFE:au") == "CME" || venue("SHFE:au") == "" {
		t.Fatalf("venue SHFE:au = %q", venue("SHFE:au"))
	}
	if !slices.ContainsFunc(localMarkets, func(in market.Instrument) bool { return in.ID == "SHFE:au" }) {
		t.Fatal("localMarkets missing SHFE:au")
	}
	if market.CTPEnabled() {
		t.Fatal("default build should not enable native CTP")
	}
}
