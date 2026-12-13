// Command pinecorpus runs a directory of Pine scripts on the exact synthetic
// bars DegenView's corpus uses and prints a per-script value checksum, so the
// two engines' plotted values can be compared script by script.
//
// Usage:
//
//	go run ./cmd/pinecorpus <dir>                 # all *.pine in dir
//	go run ./cmd/pinecorpus -list manifest.json   # slugs from DegenView manifest
//	go run ./cmd/pinecorpus -json out.json <dir>  # machine-readable results
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"candle/market"
	"candle/pine"
)

// DegenView's synthetic_bars: an LCG with a fixed seed, so both engines see
// the same prices. src/pine/tests/corpus.rs::synthetic_bars.
const (
	startMS   = int64(1_700_000_000_000)
	lcMul     = uint64(6_364_136_223_846_793_005)
	lcAdd     = uint64(1_442_695_040_888_963_407)
	fnvOffset = uint64(0xcbf2_9ce4_8422_2325)
	fnvPrime  = uint64(0x0000_0100_0000_01b3)
)

func lcg(state uint64) func() float64 {
	return func() float64 {
		state = state*lcMul + lcAdd
		return float64(state>>11) / float64(uint64(1)<<53)
	}
}

func syntheticBars(n, spacingSec int) []market.Bar {
	ivMs := int64(spacingSec) * 1000
	next := lcg(0x2545_F491_4F6C_DD1D)
	close := 100.0
	bars := make([]market.Bar, n)
	for i := range bars {
		open := close
		close = math.Max(open*(1+(next()-0.5)*0.04), 1.0)
		bars[i] = market.Bar{
			T: startMS + int64(i)*ivMs,
			O: open,
			H: math.Max(open, close) * (1 + next()*0.01),
			L: math.Min(open, close) * (1 - next()*0.01),
			C: close,
			V: 100 + next()*900,
		}
	}
	return bars
}

// checksum mirrors degenview src/pine/tests/bench.rs::checksum: FNV-1a over
// every plotted value (na as all ones), then strategy trade counts, then the
// bar count. f64 bits are mixed exactly as Rust's f64::to_bits emits them.
// candleSlots tells which plot slots belong to a plotcandle/plotbar group.
// DegenView stores candles in a separate CandleOutput, not in output.plots,
// and its checksum only hashes plots -- so these slots must be skipped to
// compare like with like.
func checksum(m *pine.Machine, s *pine.Script, bars int) uint64 {
	h := fnvOffset
	mix := func(bits uint64) {
		h ^= bits
		h *= fnvPrime
	}
	for j, plot := range m.Plots {
		if j < len(s.Plots) && s.Plots[j].Candle > 0 {
			continue
		}
		for _, v := range plot {
			if math.IsNaN(v) {
				mix(math.MaxUint64)
			} else {
				mix(math.Float64bits(v))
			}
		}
	}
	if m.Strategy != nil {
		mix(uint64(len(m.Strategy.Trades)))
		open := 0
		if m.Strategy.PosSide != 0 {
			open = 1
		}
		mix(uint64(open))
	}
	mix(uint64(bars))
	return h
}

type entry struct {
	Slug     string `json:"slug"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Hash     string `json:"hash,omitempty"`
	Plots    int    `json:"plots"`
	Warnings int    `json:"warnings"`
	Error    string `json:"error,omitempty"`
	Source   string `json:"source"`
}

func main() {
	barsN := flag.Int("bars", 1000, "synthetic bars (DegenView corpus default 1000)")
	spacing := flag.Int("spacing", 60, "seconds per bar (DegenView corpus default 60)")
	list := flag.String("list", "", "DegenView manifest.json: only run fetched slugs")
	out := flag.String("json", "", "write results as JSON")
	dump := flag.String("dump", "", "slug to dump per-plot value summaries")
	flag.Parse()

	ivMs := int64(*spacing) * 1000
	bars := syntheticBars(*barsN, *spacing)
	env := pine.Env{
		Tick: 0.01, Ticker: "BTCUSDT", IntervalMs: ivMs,
		Period: periodOf(ivMs), Loc: time.UTC, LastClosed: true,
	}

	files := map[string]string{} // slug -> path
	if *list != "" {
		type mEntry struct {
			Slug   string `json:"slug"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		}
		data, err := os.ReadFile(*list)
		if err != nil {
			fatal(err)
		}
		var manifest []mEntry
		if err := json.Unmarshal(data, &manifest); err != nil {
			fatal(err)
		}
		dir := filepath.Dir(*list)
		// DegenView keeps scripts in .pine-corpus/<kind>/<slug>.pine; the
		// manifest sits in src/pine/corpus, so look in the sibling cache.
		for _, e := range manifest {
			if e.Status != "fetched" {
				continue
			}
			for _, candidate := range []string{
				filepath.Join(dir, "../../../.pine-corpus", e.Kind, e.Slug+".pine"),
				filepath.Join(dir, e.Kind, e.Slug+".pine"),
			} {
				if _, err := os.Stat(candidate); err == nil {
					files[e.Slug] = candidate
					break
				}
			}
		}
	} else {
		args := flag.Args()
		if len(args) == 0 {
			fmt.Fprintln(os.Stderr, "usage: pinecorpus [-bars N] [-spacing S] [-list manifest.json] [-json out.json] <dir>")
			os.Exit(2)
		}
		for _, dir := range args {
			matches, _ := filepath.Glob(filepath.Join(dir, "*.pine"))
			for _, p := range matches {
				files[strings.TrimSuffix(filepath.Base(p), ".pine")] = p
			}
		}
	}

	slugs := make([]string, 0, len(files))
	for s := range files {
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)

	results := make([]entry, 0, len(slugs))
	for _, slug := range slugs {
		path := files[slug]
		e := entry{Slug: slug, Source: path}
		src, err := os.ReadFile(path)
		if err != nil {
			e.Status, e.Error = "read-error", err.Error()
			results = append(results, e)
			continue
		}
		s, err := pine.Compile(string(src))
		if err != nil {
			e.Status, e.Error = "compile-error", err.Error()
			results = append(results, e)
			continue
		}
		e.Plots = len(s.Plots)
		e.Warnings = len(s.Warnings)
		m := s.Run(nil, bars, nil, 0, env)
		if m.Err != nil {
			e.Status, e.Error = "runtime-error", m.Err.Error()
			results = append(results, e)
			continue
		}
		e.Status = "ok"
		e.Hash = fmt.Sprintf("%016x", checksum(m, s, len(bars)))
		if *dump != "" && *dump == slug {
			dumpPlots(s, m, bars)
			for j, plot := range m.Plots {
				vals := make([]string, len(plot))
				for i, v := range plot {
					if math.IsNaN(v) {
						vals[i] = "na"
					} else {
						vals[i] = fmt.Sprintf("%016x", math.Float64bits(v))
					}
				}
				fmt.Printf("PLOT %d %s\n", j, strings.Join(vals, ","))
			}
		}
		results = append(results, e)
	}

	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		if err := enc.Encode(results); err != nil {
			fatal(err)
		}
		f.Close()
	}
	for _, r := range results {
		if r.Error != "" {
			fmt.Printf("%-12s %-14s %s\n", r.Slug, r.Status, r.Error)
		} else {
			fmt.Printf("%-12s %-14s values=%s plots=%d warnings=%d\n", r.Slug, r.Status, r.Hash, r.Plots, r.Warnings)
		}
	}
	ok, bad := 0, 0
	for _, r := range results {
		if r.Status == "ok" {
			ok++
		} else {
			bad++
		}
	}
	fmt.Fprintf(os.Stderr, "pinecorpus: %d ok, %d failed\n", ok, bad)
}

// dumpPlots prints, for each plot, the first bar where its value differs from
// the previous one, so an engine mismatch can be traced to a specific bar.
func dumpPlots(s *pine.Script, m *pine.Machine, bars []market.Bar) {
	fmt.Printf("\n=== dump: %d plots, %d bars ===\n", len(m.Plots), len(bars))
	for j, plot := range m.Plots {
		name := ""
		if j < len(s.Plots) {
			name = s.Plots[j].Title
			if s.Plots[j].Candle > 0 {
				name += fmt.Sprintf(" [candle group %d]", s.Plots[j].Candle)
			}
		}
		changed := 0
		first := ""
		var last float64 = math.NaN()
		for i, v := range plot {
			if i == 0 || (math.IsNaN(v) != math.IsNaN(last)) || (!math.IsNaN(v) && v != last) {
				if changed < 6 {
					first += fmt.Sprintf(" [%d]=%g", i, v)
				}
				changed++
			}
			last = v
		}
		fmt.Printf("plot %2d %-40s changes=%d%s\n", j, name, changed, first)
	}
	fmt.Println()
}

func periodOf(iv int64) string {
	switch iv {
	case 60_000:
		return "1"
	case 86_400_000:
		return "D"
	case 604_800_000:
		return "W"
	}
	return fmt.Sprintf("%d", iv/60_000)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "pinecorpus:", err)
	os.Exit(2)
}
