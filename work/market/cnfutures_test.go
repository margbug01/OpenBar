package market

import "testing"

func TestIsCnFuture(t *testing.T) {
	for _, id := range []string{"SHFE:au", "DCE:i", "CZCE:SA", "CFFEX:IF", "INE:sc", "GFEX:si", "SHFE:au2506", "CZCE:SR505"} {
		if !IsCnFuture(id) {
			t.Fatalf("%s should be a CN future", id)
		}
		if !IsListed(id) {
			t.Fatalf("%s should be listed", id)
		}
	}
	for _, id := range []string{"CME:NQ", "SSE:600795", "BTCUSDT", "US:AAPL"} {
		if IsCnFuture(id) {
			t.Fatalf("%s should not be a CN future", id)
		}
	}
}

func TestTqSymbol(t *testing.T) {
	cases := map[string]string{
		"SHFE:au":     "KQ.m@SHFE.au",
		"SHFE:au2506": "SHFE.au2506",
		"DCE:i2509":   "DCE.i2509",
		"CZCE:SR505":  "CZCE.SR505",
		"CFFEX:IF2506": "CFFEX.IF2506",
	}
	for id, want := range cases {
		got, ok := TqSymbol(id)
		if !ok || got != want {
			t.Fatalf("%s: got %q ok=%v want %q", id, got, ok, want)
		}
	}
}

func TestCTPInstrument(t *testing.T) {
	got, ok := CTPInstrument("SHFE:au2506")
	if !ok || got != "au2506" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
	if _, ok := CTPInstrument("SHFE:au"); ok {
		t.Fatal("main continuous has no CTP instrument")
	}
}

func TestCnFuturesCatalog(t *testing.T) {
	if len(CnFutures) < 40 {
		t.Fatalf("expected a full product list, got %d", len(CnFutures))
	}
	ids := map[string]bool{}
	for _, in := range CnFutures {
		if !in.Future || in.Tick <= 0 || in.Ticker == "" || in.Venue == "" {
			t.Fatalf("bad instrument %+v", in)
		}
		if ids[in.ID] {
			t.Fatalf("duplicate %s", in.ID)
		}
		ids[in.ID] = true
		in2, ok := InstrumentOf(in.ID)
		if !ok || in2.ID != in.ID {
			t.Fatalf("InstrumentOf(%s) = %+v ok=%v", in.ID, in2, ok)
		}
	}
}

func TestSectionOfCnFuture(t *testing.T) {
	// sectionOf lives in package main; here we only check routing predicates.
	if !IsCnFuture("SHFE:rb") {
		t.Fatal("SHFE:rb")
	}
}
