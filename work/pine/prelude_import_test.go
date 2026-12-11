package pine

import (
	"math"
	"strings"
	"testing"
)

// The eleven indicators TradingView defines in Pine itself live in our
// prelude. They must all compile and give a value once their window fills.
func TestPreludeTaFunctions(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("prelude ta")
[bbBasis, bbUpper, bbLower] = ta.bb(close, 3, 1)
bbw = ta.bbw(close, 3, 1)
[kcBasis, kcUpper, kcLower] = ta.kc(close, 3, 1, false)
kcw = ta.kcw(close, 3, 1, false)
mfi = ta.mfi(close, 3)
wpr = ta.wpr(3)
cmo = ta.cmo(close, 3)
tsi = ta.tsi(close, 2, 3)
[plusDI, minusDI, adx] = ta.dmi(3, 3)
[superTrend, direction] = ta.supertrend(2, 3)
sar = ta.sar(0.02, 0.02, 0.2)
plot(bbBasis)
plot(bbw)
plot(kcBasis)
plot(kcw)
plot(mfi)
plot(wpr)
plot(cmo)
plot(tsi)
plot(plusDI)
plot(superTrend)
plot(sar)
`, closes(1, 2, 3, 4, 5, 6, 7, 8, 9, 10))
	if len(m.Plots) != 11 {
		t.Fatalf("got %d plots, want 11", len(m.Plots))
	}
	for j, p := range m.Plots {
		if math.IsNaN(p[len(p)-1]) {
			t.Errorf("plot %d is na on the last bar", j)
		}
	}
	checkPlot(t, m, 0, na, na, 2, 3, 4, 5, 6, 7, 8, 9)
}

type testResolver map[string]string

func (r testResolver) SourceForLibrary(path string) (string, bool) {
	s, ok := r[path]
	return s, ok
}

// An import's exported functions become available under the alias, as in
// TradingView. Without a resolver the import is an error, not a silent no-op.
func TestImportLibrary(t *testing.T) {
	src := `//@version=6
indicator("imported")
import user/Stats/1 as stats
plot(stats.double(close))
`
	r := testResolver{"user/Stats/1": "double(x) => x * 2"}
	s, err := CompileWithLibraries(src, r)
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, closes(1, 2), nil, 0, Env{IntervalMs: 3_600_000, Period: "60"})
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	checkPlot(t, m, 0, 2, 4)

	if _, err := Compile(src); err == nil || !strings.Contains(err.Error(), "找不到库") {
		t.Fatalf("compile without resolver: %v", err)
	}
	if _, err := CompileWithLibraries(src, testResolver{}); err == nil || !strings.Contains(err.Error(), "找不到库") {
		t.Fatalf("compile with an empty resolver: %v", err)
	}
}

func TestImportNeedsPathAndAlias(t *testing.T) {
	for _, src := range []string{
		"//@version=6\nindicator(\"x\")\nimport foo/bar",
		"//@version=6\nindicator(\"x\")\nimport foo/bar/1 as 9",
	} {
		if _, err := Compile(src); err == nil || !strings.Contains(err.Error(), "import") {
			t.Fatalf("%q: %v", src, err)
		}
	}
}
