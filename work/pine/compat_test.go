package pine

import (
	"strings"
	"testing"

	"candle/market"
)

// A string input's options may be its third argument, not only named.
func TestInputOptionsInPlace(t *testing.T) {
	s, err := Compile("//@version=6\nindicator(\"x\")\ntz = input.string(\"New York\", \"Zone\", [\"New York\", \"London\", \"UTC\"], group = \"g\")\nplot(str.length(tz))\n")
	if err != nil {
		t.Fatal(err)
	}
	in := s.Inputs[0]
	if in.Kind != "string" || strings.Join(in.Options, ",") != "New York,London,UTC" || in.Def != 0 {
		t.Fatalf("input: kind %s, options %v, def %v", in.Kind, in.Options, in.Def)
	}
}

// A library runs as an indicator, its exported types, enums and functions
// usable in its own body, with a warning that nothing can import it.
func TestLibraryRunsAsIndicator(t *testing.T) {
	s, m := run(t, `//@version=6
library("Stats", overlay = true)
export type Counter
    int hits = 0
export enum Side
    up
    down
export twice(float x) =>
    x * 2
var c = Counter.new()
c.hits += 1
plot(twice(c.hits))
plot(Side.down == Side.down ? 1 : 0)
`, closes(1, 2))
	checkPlot(t, m, 0, 2, 4)
	checkPlot(t, m, 1, 1, 1)
	if s.Title != "Stats" || !s.Overlay || len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0].Msg, "import") {
		t.Fatalf("title %q, overlay %v, warnings %v", s.Title, s.Overlay, s.Warnings)
	}
}

// A function may hand back text beside numbers, as [name, value] = f().
func TestTupleOfTextAndNumbers(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
f(float x) =>
    [str.tostring(x), x * 2]
[name, doubled] = f(close)
plot(str.length(name))
plot(doubled)
`, closes(1, 2))
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 2, 4)
}

// The same, chosen by if: the branch's values are the tuple's.
func TestTupleOfTextChosenByIf(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
g(float x) =>
    if x > 0
        ["up", x]
    else
        ["dn", -x]
[side, mag] = g(open - close)
plot(str.length(side) + mag)
`, closes(1, 2))
	checkPlot(t, m, 0, 2)
}

// timestamp takes a time zone, in the calendar functions too.
func TestTimestampTimezone(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
t = timestamp("UTC", 2024, 1, 1, 0, 0)
plot(t)
plot(hour(t, "Asia/Tokyo"))
plot(hour(t, "New York"))
plot(timestamp("2024-01-01", "12:30"))
`, closes(1, 2))
	checkPlot(t, m, 0, 1704067200000)
	checkPlot(t, m, 1, 9)
	checkPlot(t, m, 2, 19) // the evening before in New York
	checkPlot(t, m, 3, 1704112200000)
}

// syminfo splits the exchange from the ticker, and works out the price steps.
func TestSyminfoPrefixAndPricescale(t *testing.T) {
	s, err := Compile("//@version=6\nindicator(\"x\")\nplot(str.length(syminfo.prefix) * 100 + str.length(syminfo.ticker))\nplot(syminfo.pricescale)\nplot(str.length(syminfo.root))\n")
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1, 2), nil, 0, Env{Ticker: "BINANCE:BTCUSDT.P", Tick: 0.01})
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	checkPlot(t, m, 0, 709)
	checkPlot(t, m, 1, 100)
	checkPlot(t, m, 2, 7) // BTCUSDT, without the perpetual's .P
}

// request.security_lower_tf takes a tuple of expressions and gives a tuple
// of arrays, one value each on this chart.
func TestSecurityLowerTuple(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
[a, b] = request.security_lower_tf(syminfo.tickerid, "1", [high, low])
plot(array.size(a) + array.size(b))
`, []market.Bar{{T: 0, O: 1, H: 2, L: 0.5, C: 1.5, V: 10}})
	checkPlot(t, m, 0, 2)
}
