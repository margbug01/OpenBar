package pine

import (
	"math"
	"testing"
)

// The names the compiled v6 reference lists that the engine did not know:
// the aggressor, backadjustment and settlement_as_close enums,
// runtime.calculation.mode, the quote and footprint feeds (na here, as the
// dividends fields are), and string(), the type cast.

func TestAggressorAndAdjustmentEnums(t *testing.T) {
	_, m := run(t, `indicator("x")
plot(aggressor.buy)
plot(aggressor.sell)
plot(backadjustment.on)
plot(settlement_as_close.off)
plot(runtime.calculation.mode == runtime.calculation.mode.chart ? 1 : 0)
`, closes(1))
	want := []float64{1, 2, 2, 1, 1}
	for j, v := range want {
		if got := m.Plots[j][0]; got != v {
			t.Fatalf("plot %d: %v, want %v", j, got, v)
		}
	}
}

func TestQuoteAndFootprintFeedsReadNA(t *testing.T) {
	_, m := run(t, `indicator("x")
plot(bid)
plot(ask)
plot(aggressor_side)
plot(footprint.rows())
plot(footprint.poc())
plot(volume_row.delta(footprint.get_row_by_price(close)))
`, closes(1))
	for j := range m.Plots {
		if !math.IsNaN(m.Plots[j][0]) {
			t.Fatalf("plot %d: %v, want na", j, m.Plots[j][0])
		}
	}
}

func TestStringCast(t *testing.T) {
	_, m := run(t, `indicator("x")
plot(str.length(string(close)))
plot(str.length(string(12345)) == 5 ? 1 : 0)
`, closes(1))
	if got := m.Plots[0][0]; got <= 0 {
		t.Fatalf("string(close) length %v", got)
	}
	if got := m.Plots[1][0]; got != 1 {
		t.Fatalf("string(12345) length check %v", got)
	}
}

// map.get(m, k) and m.get(k) both compile, the reference's two forms.
func TestContainerNamespaceAndMethodForms(t *testing.T) {
	_, m := run(t, `indicator("x")
m = map.new<string, int>()
map.put(m, "a", 7)
n = matrix.new<float>(2, 2, 3)
plot(map.get(m, "a"))
plot(m.get("a"))
plot(map.size(m))
plot(matrix.rows(n))
plot(n.rows())
`, closes(1))
	for j, want := range []float64{7, 7, 1, 2, 2} {
		if got := m.Plots[j][0]; got != want {
			t.Fatalf("plot %d: %v, want %v", j, got, want)
		}
	}
}
