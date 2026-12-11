package pine

import (
	"math"
	"testing"
)

// samePlot is whether two machines drew the same plots over the same bars.
func samePlot(a, b *Machine) (plot, bar int, ok bool) {
	if len(a.Plots) != len(b.Plots) {
		return -1, -1, false
	}
	for j := range a.Plots {
		x, y := a.Plots[j], b.Plots[j]
		if len(x) != len(y) {
			return j, -1, false
		}
		for i := range x {
			same := math.Float64bits(x[i]) == math.Float64bits(y[i])
			if !same && math.IsNaN(x[i]) && math.IsNaN(y[i]) {
				same = true
			}
			if !same {
				return j, i, false
			}
		}
	}
	return 0, 0, true
}

// A live machine, run on the newest bar again as a chart does, must work out
// what a run from the first bar does: the prefix it skips is the same history.
func TestLiveMatchesFullRun(t *testing.T) {
	for _, name := range []string{"chan", "smc", "rsi_div", "supertrend"} {
		t.Run(name, func(t *testing.T) {
			s := shippedScript(t, name)
			bars := testBars(420)
			env := Env{Period: "60", IntervalMs: 3600000}
			m := s.Run(nil, bars[:300], nil, 0, env)
			if m.Err != nil {
				t.Fatal(m.Err)
			}
			check := func(at int) {
				t.Helper()
				want := s.Run(nil, bars[:at], nil, 0, env)
				if want.Err != nil {
					t.Fatalf("full run at %d: %v", at, want.Err)
				}
				if plot, bar, ok := samePlot(m, want); !ok {
					t.Fatalf("plot %d bar %d differs from a full run at %d", plot, bar, at)
				}
			}
			for i := 300; i < len(bars); i++ {
				bars[i].C = bars[i].O + 0.125
				m = s.Run(m, bars[:i+1], nil, 0, env)
				if m.Err != nil {
					t.Fatalf("tick at %d: %v", i, m.Err)
				}
				check(i + 1)

				env.LastClosed = true
				m = s.Run(m, bars[:i+1], nil, 0, env)
				if m.Err != nil {
					t.Fatalf("close at %d: %v", i, m.Err)
				}
				check(i + 1)

				env.LastClosed = false
				if i+1 < len(bars) {
					m = s.Run(m, bars[:i+2], nil, 0, env)
					if m.Err != nil {
						t.Fatalf("append at %d: %v", i, m.Err)
					}
					check(i + 2)
				}
			}
		})
	}
}

// A changed history invalidates the prefix: the machine runs from the bar
// that changed, not from the newest.
func TestLiveRerunsChangedHistory(t *testing.T) {
	s := shippedScript(t, "supertrend")
	bars := testBars(300)
	env := Env{Period: "60", IntervalMs: 3600000}
	m := s.Run(nil, bars, nil, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	bars[100].C += 12
	m = s.Run(m, bars, nil, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	want := s.Run(nil, bars, nil, 0, env)
	if plot, bar, ok := samePlot(m, want); !ok {
		t.Fatalf("plot %d bar %d differs after a history change", plot, bar)
	}
}

// Inputs that change mean every bar is worked out again.
func TestLiveChangedInputsRunAll(t *testing.T) {
	s := shippedScript(t, "rsi_div")
	bars := testBars(200)
	env := Env{Period: "60", IntervalMs: 3600000}
	m := s.Run(nil, bars, nil, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	m = s.Run(m, bars, []float64{7}, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	if m.lastFrom != 0 {
		t.Fatalf("ran from bar %d with new inputs", m.lastFrom)
	}
	want := s.Run(nil, bars, []float64{7}, 0, env)
	if plot, bar, ok := samePlot(m, want); !ok {
		t.Fatalf("plot %d bar %d differs with new inputs", plot, bar)
	}
}
