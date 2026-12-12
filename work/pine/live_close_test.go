package pine

import "testing"

// A live machine must work out what a run from the first bar does as the
// newest bar ticks and then closes, running only the newest bar again when
// nothing it read of the history changed.
func TestLiveCloseParity(t *testing.T) {
	for _, name := range []string{"chan", "smc", "rsi_div", "supertrend"} {
		t.Run(name, func(t *testing.T) {
			s := shippedScript(t, name)
			bars := testBars(180)
			env := Env{Period: "60", IntervalMs: 3600000}
			m := s.Run(nil, bars[:170], nil, 0, env)
			if m.Err != nil {
				t.Fatal(m.Err)
			}
			for i := 170; i < len(bars); i++ {
				for _, closed := range []bool{false, true} {
					env.LastClosed = closed
					bars[i].C = bars[i].O + 0.125
					m = s.Run(m, bars[:i+1], nil, 0, env)
					if m.Err != nil {
						t.Fatalf("bar %d closed %t: %v", i, closed, m.Err)
					}
					want := s.Run(nil, bars[:i+1], nil, 0, env)
					if plot, bar, ok := samePlot(m, want); !ok {
						t.Fatalf("bar %d closed %t: plot %d bar %d differs from a full run", i, closed, plot, bar)
					}
				}
			}
		})
	}
}

// The calendar is part of the inputs: a closure answering the same trading
// days leaves the history alone, another one replays it.
func TestLiveCalendarInvalidation(t *testing.T) {
	s, err := Compile("//@version=6\nindicator(\"dates\")\nplot(time(\"D\"))")
	if err != nil {
		t.Fatal(err)
	}
	bars := testBars(200)
	calendar := func(offset int64) func(int64) int64 {
		return func(ts int64) int64 { return (ts+offset)/86_400_000*86_400_000 - offset }
	}
	env := Env{Period: "60", IntervalMs: 3600000, DayOf: calendar(0)}
	m := s.Run(nil, bars, nil, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	// Another closure answering the same days keeps the prefix.
	env.DayOf = calendar(0)
	env.LastClosed = true
	m = s.Run(m, bars, nil, 0, env)
	if m.lastFrom != len(bars)-1 {
		t.Fatalf("an equivalent calendar replayed from bar %d", m.lastFrom)
	}
	env.DayOf = calendar(3_600_000)
	env.LastClosed = false
	m = s.Run(m, bars, nil, 0, env)
	if m.lastFrom != 0 {
		t.Fatalf("a changed calendar ran only from bar %d", m.lastFrom)
	}
	want := s.Run(nil, bars, nil, 0, env)
	if plot, bar, ok := samePlot(m, want); !ok {
		t.Fatalf("plot %d bar %d differs from a full run after a calendar change", plot, bar)
	}
}

// A script reading the last confirmed history bar repaints it when the newest
// bar closes, and one that does not keeps running only the newest bar.
func TestLiveLastHistory(t *testing.T) {
	s, err := Compile("//@version=6\nindicator(\"h\")\nplot(barstate.islastconfirmedhistory ? close : na)\nplot(last_bar_index)")
	if err != nil {
		t.Fatal(err)
	}
	bars := testBars(120)
	env := Env{Period: "60", IntervalMs: 3600000}
	m := s.Run(nil, bars, nil, 0, env)
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	env.LastClosed = true
	m = s.Run(m, bars, nil, 0, env)
	if m.lastFrom != 0 {
		t.Fatalf("a closed bar left the last confirmed history alone: ran from %d", m.lastFrom)
	}
	want := s.Run(nil, bars, nil, 0, env)
	if plot, bar, ok := samePlot(m, want); !ok {
		t.Fatalf("plot %d bar %d differs from a full run", plot, bar)
	}
	plain, err := Compile("//@version=6\nindicator(\"ma\")\nplot(ta.sma(close, 20))")
	if err != nil {
		t.Fatal(err)
	}
	env.LastClosed = false
	m = plain.Run(nil, bars, nil, 0, env)
	env.LastClosed = true
	m = plain.Run(m, bars, nil, 0, env)
	if m.lastFrom != len(bars)-1 {
		t.Fatalf("a close replayed a script that does not read it, from bar %d", m.lastFrom)
	}
}
