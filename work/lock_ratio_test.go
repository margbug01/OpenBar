package main

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// LockScaleRatio zooms the price axis with the time axis, but only when the
// axis is held by hand: an automatic one goes on fitting the bars in sight,
// and ratioZoom takes it as it is rather than fixing it.
func TestLockScaleRatioZoomsBothAxes(t *testing.T) {
	a := testApp()
	a.plotH = 400
	a.axis = axis{h: 400, top: 0.1, bottom: 0.9}
	a.lockRatio = true

	// Before a frame has shown prices, nothing is held by hand.
	a.scale = prices{}
	a.ratioZoom(0.5, a.plotH/2)
	if a.scale != (prices{}) {
		t.Fatalf("an axis with nothing shown was zoomed: %+v", a.scale)
	}

	// Prices on screen must not turn an automatic axis into a held-by-hand
	// one: this is the case the first version of this missed.
	a.scale = prices{}
	a.shown = prices{lo: 100, hi: 200}
	a.ratioZoom(0.5, a.plotH/2)
	if a.scale.manual || a.scale != (prices{}) {
		t.Fatalf("an automatic axis was held by hand by ratioZoom: %+v", a.scale)
	}

	// Held by hand, the price range narrows about the price under the pointer.
	a.scale = prices{manual: true, lo: 100, hi: 200}
	a.shown = prices{lo: 100, hi: 200}
	before := a.scale
	a.ratioZoom(0.5, a.plotH/2)
	if a.scale == before {
		t.Fatalf("a manual scale was not zoomed by ratioZoom")
	}
	if !(a.scale.lo > before.lo && a.scale.hi < before.hi) {
		t.Fatalf("zoomed to lo %v hi %v, want both ends inside", a.scale.lo, a.scale.hi)
	}

	// Off, the price axis is left to its own.
	a.lockRatio = false
	held := a.scale
	a.ratioZoom(0.25, a.plotH/2)
	if a.scale != held {
		t.Fatalf("ratioZoom zoomed with LockScaleRatio off: %+v, want %+v", a.scale, held)
	}
}

// 锁定价格标尺比率 and 自动缩放价格 are inverses: turning one on turns the
// other off.
func TestLockScaleRatioIsInverseOfAutoScale(t *testing.T) {
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	a.shown = prices{lo: 100, hi: 200}

	// 自动缩放价格 on: an automatic axis, the ratio's lock off.
	a.setAutoScale(true)
	if a.scale.manual {
		t.Fatalf("自动缩放价格 on left the axis held: %+v", a.scale)
	}
	if a.lockRatio {
		t.Fatal("自动缩放价格 on left 锁定价格标尺比率 on")
	}

	// Turning the ratio's lock on holds the axis, so auto is off.
	a.setLockScaleRatio(true)
	if !a.lockRatio {
		t.Fatal("锁定价格标尺比率 did not turn on")
	}
	if !a.scale.manual {
		t.Fatalf("锁定价格标尺比率 on left 自动缩放价格 on: %+v", a.scale)
	}

	// Turning auto back on releases the axis and clears the lock.
	a.setAutoScale(true)
	if a.scale.manual {
		t.Fatalf("自动缩放价格 on left the axis held: %+v", a.scale)
	}
	if a.lockRatio {
		t.Fatal("自动缩放价格 on left 锁定价格标尺比率 on")
	}

	// 自动缩放价格 off holds the axis, which keeps the ratio's own move legal.
	a.setAutoScale(false)
	if !a.scale.manual {
		t.Fatalf("自动缩放价格 off left an automatic axis: %+v", a.scale)
	}
	if a.lockRatio {
		t.Fatal("自动缩放价格 off did not leave 锁定价格标尺比率 off")
	}

	// Both off is a valid state: the axis is held by hand and the ratio is
	// not locked. Turning the lock off must leave auto off as well.
	a.setLockScaleRatio(true)
	a.setLockScaleRatio(false)
	if !a.scale.manual || a.lockRatio {
		t.Fatalf("both off: manual %v lock %v, want manual and unlocked", a.scale.manual, a.lockRatio)
	}
	a.setAutoScale(false)
	if !a.scale.manual || a.lockRatio {
		t.Fatalf("both off kept after 自动缩放价格 off: manual %v lock %v", a.scale.manual, a.lockRatio)
	}
}

// At the time axis's own limits the price axis stays put: the ratio follows
// the zoom the time axis really took, not the one asked for.
func TestLockScaleRatioFollowsAppliedTimeZoom(t *testing.T) {
	a := testApp()
	a.plotW, a.plotH = 900, 400
	a.axis = axis{h: 400, top: 0.1, bottom: 0.9}
	a.lockRatio = true
	n := len(a.bars)
	a.shown = prices{lo: 100, hi: 200}
	a.scale = prices{manual: true, lo: 100, hi: 200}

	// At the widest spacing, zooming in changes nothing on either axis.
	a.view.spacing = a.widest()
	before := a.scale
	a.zoomTime(2, 300, 200, n)
	if a.view.spacing != a.widest() || a.scale != before {
		t.Fatalf("zooming past the widest time spacing changed view %v or scale %+v", a.view, a.scale)
	}

	// At the narrowest spacing, zooming out changes nothing either.
	a.view.spacing = minSpacing
	before = a.scale
	a.zoomTime(0.5, 300, 200, n)
	if a.view.spacing != minSpacing || a.scale != before {
		t.Fatalf("zooming past the narrowest time spacing changed view %v or scale %+v", a.view, a.scale)
	}

	// Zooming past the limit scales the prices only as far as the time axis went.
	a.view.spacing = a.widest() / 1.25
	before = a.scale
	a.zoomTime(2, 300, 200, n)
	want := float64(1.25)
	if !near(a.view.spacing, a.widest()) {
		t.Fatalf("time spacing %v after clamping, want %v", a.view.spacing, a.widest())
	}
	got := (before.hi - before.lo) / (a.scale.hi - a.scale.lo)
	if math.Abs(got-want) > want*1e-6 {
		t.Fatalf("price scaled by %v, want the applied %v", got, want)
	}
}

// A price-to-bar ratio can be shown, read and typed by hand: typing a ratio
// scales the held price axis to it, around the middle of the visible band.
func TestScaleRatioManualEntryAndDisplay(t *testing.T) {
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	a.plotW, a.plotH = 900, 400
	a.axis = axis{h: 400, top: 0.1, bottom: 0.9}
	a.view.spacing = 10
	a.lockRatio = true
	a.scale = prices{manual: true, lo: 100, hi: 200}
	a.shown = a.scale
	start := a.scaleRatio()
	if start <= 0 {
		t.Fatalf("no ratio for the shown range: %v", start)
	}
	target := start * 2
	a.setScaleRatio(target)
	if got := a.scaleRatio(); math.Abs(got-target) > target*1e-9 {
		t.Fatalf("ratio after typing %v: %v, want %v", target, got, target)
	}
	if a.ratioTarget != target || a.ratioSetting() != target {
		t.Fatalf("stored ratio target %v, display %v; want %v", a.ratioTarget, a.ratioSetting(), target)
	}
	if saved := loadSettings(a.file); len(saved.Charts) == 0 || !saved.Charts[0].LockScaleRatio || math.Abs(saved.Charts[0].ScaleRatio-target) > target*1e-9 {
		t.Fatalf("saved chart %+v; want lock on and ratio %v", saved.Charts, target)
	}
	for r, want := range map[float64]string{
		0.5537:  "0.5537",
		20:      "20",
		0.00001: "0.00001",
		2e-8:    "0.00000002",
	} {
		if got := formatScaleRatio(r); got != want {
			t.Errorf("formatScaleRatio(%v) = %q, want %q", r, got, want)
		}
	}
	bad := chartSettings{LockScaleRatio: true, ScaleRatio: math.NaN()}
	bad.fix()
	if bad.ScaleRatio != 0 {
		t.Fatalf("a damaged ratio was kept: %v", bad.ScaleRatio)
	}
	unlocked := chartSettings{ScaleRatio: 10}
	unlocked.fix()
	if unlocked.ScaleRatio != 0 {
		t.Fatalf("an unlocked chart kept a ratio: %v", unlocked.ScaleRatio)
	}
}

// Each chart in a split screen keeps its own ratio when time sync zooms the
// other charts: the synced spacing change scales each chart's own price axis
// by its ratio, not by the source chart's ratio.
func TestLockScaleRatioSyncKeepsEachChartRatio(t *testing.T) {
	a := layoutApp("2v", [2]string{"ETHUSDT", "1h"})
	a.file = filepath.Join(t.TempDir(), "settings.json")
	a.set.Sync.Time = true
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	for i, c := range a.cells[:2] {
		a.on(c, func() {
			lo, hi := a.shown.lo, a.shown.hi
			switch i {
			case 0:
				a.scale = prices{manual: true, lo: lo * 0.8, hi: hi * 1.2}
			case 1:
				a.scale = prices{manual: true, lo: lo * 0.6, hi: hi * 1.4}
			}
			c.repaintData()
		})
	}
	tt.Frame()
	tt.Frame()
	for _, c := range a.cells[:2] {
		a.on(c, func() {
			a.lockRatio = true
			a.ratioTarget = a.scaleRatio()
			c.repaintData()
		})
	}
	tt.Frame()
	tt.Frame()
	var before [2]float64
	for i, c := range a.cells[:2] {
		a.on(c, func() { before[i] = a.scaleRatio() })
	}
	if before[0] == 0 || before[1] == 0 || math.Abs(before[0]-before[1]) <= before[0]*1e-6 {
		t.Fatalf("test charts should start with different ratios: %v, %v", before[0], before[1])
	}
	src := a.cells[0]
	var srcSpacing float32
	a.on(src, func() {
		a.zoomTime(0.75, a.plotW/2, a.plotH/2, len(a.bars))
		srcSpacing = a.view.spacing
		a.syncTime()
	})
	tt.Frame()
	tt.Frame()
	for i, c := range a.cells[:2] {
		a.on(c, func() {
			if i == 1 && !near(a.view.spacing, srcSpacing) {
				t.Fatalf("synced spacing %v, source %v", a.view.spacing, srcSpacing)
			}
			if got := a.scaleRatio(); math.Abs(got-before[i]) > before[i]*1e-6 {
				t.Fatalf("chart %d ratio broke in sync: %v, want %v", i, got, before[i])
			}
		})
	}
}

// A stored locked ratio is applied when a chart is first fitted.
func TestLockScaleRatioStoredOnOpen(t *testing.T) {
	set := defaultSettings()
	set.Charts[0].LockScaleRatio = true
	set.Charts[0].ScaleRatio = 10
	a := testAppFrom(set)
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	if !a.scale.manual {
		t.Fatalf("locked chart opened automatic: %+v", a.scale)
	}
	if got := a.scaleRatio(); math.Abs(got-10) > 10*1e-6 {
		t.Fatalf("stored ratio 10 shown as %v", got)
	}
}

// The settings field shows the ratio and edits it by hand; confirming saves it.
func TestLockScaleRatioSettingsRatioField(t *testing.T) {
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	a.openSettingsPage("坐标")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTextField, lang.T("价格/柱比率")); !ok {
		t.Fatal("settings lack the price/bar ratio field")
	}
	click(t, tt, lang.T("锁定价格标尺比率"))
	if !a.lockRatio || !a.scale.manual || a.ratioTarget <= 0 {
		t.Fatalf("lock checkbox left lock=%v manual=%v target=%v", a.lockRatio, a.scale.manual, a.ratioTarget)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, lang.T("价格/柱比率"))
	if !ok {
		t.Fatal("ratio field missing after toggling lock")
	}
	target := a.ratioTarget * 1.5
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	press(tt, ui.Cmd, ui.KeyA)
	for _, ch := range strconv.FormatFloat(target, 'f', -1, 64) {
		tt.Type(string(ch))
		tt.Frame()
	}
	if got := a.scaleRatio(); math.Abs(got-target) > target*1e-5 {
		t.Fatalf("typed ratio %v, chart ratio %v", target, got)
	}
	if math.Abs(a.ratioTarget-target) > target*1e-9 {
		t.Fatalf("typed ratio stored %v, want %v", a.ratioTarget, target)
	}
	click(t, tt, "确认")
	if saved := loadSettings(a.file); len(saved.Charts) == 0 || !saved.Charts[0].LockScaleRatio || math.Abs(saved.Charts[0].ScaleRatio-target) > target*1e-9 {
		t.Fatalf("saved charts %+v, want lock on and %v", saved.Charts, target)
	}
	tt.RightClickAt(testPoint(chartLeft(a)+300, 300))
	menu := tt.Menu()
	wantMenu := lang.F("锁定价格标尺比率（%s）", formatScaleRatio(a.ratioSetting()))
	if !slices.Contains(menu, wantMenu) {
		t.Fatalf("chart menu lacks %q: %v", wantMenu, menu)
	}
}

// Cancel puts the price axis and its locked ratio back as they were.
func TestLockScaleRatioSettingsCancel(t *testing.T) {
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	beforeScale, beforeRatio := a.scale, a.ratioTarget
	a.openSettingsPage("坐标")
	tt.Frame()
	tt.Frame()
	click(t, tt, lang.T("锁定价格标尺比率"))
	if !a.lockRatio || a.ratioTarget <= 0 {
		t.Fatalf("locking in settings left lock=%v ratio=%v", a.lockRatio, a.ratioTarget)
	}
	clipboard := a.scale
	click(t, tt, "确认")
	if a.scale != clipboard {
		t.Fatalf("确认 changed scale from %+v to %+v", clipboard, a.scale)
	}
	// Reopen, lock is on; uncheck, edit nothing, then cancel restores all.
	beforeScale, beforeRatio = a.scale, a.ratioTarget
	openSettings(t, tt, "坐标")
	click(t, tt, lang.T("锁定价格标尺比率"))
	click(t, tt, "取消")
	if !a.lockRatio || a.scale != beforeScale || a.ratioTarget != beforeRatio {
		t.Fatalf("取消 left lock=%v scale=%+v (want %+v) ratio=%v (want %v)", a.lockRatio, a.scale, beforeScale, a.ratioTarget, beforeRatio)
	}
}

// The lock and its ratio belong to each chart; 价格坐标 sync copies them to
// the other charts of the group when enabled.
func TestLockScaleRatioPerChartWithPriceScaleSync(t *testing.T) {
	a := layoutApp("2v", [2]string{"ETHUSDT", "1h"})
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	a.setActive(0)
	a.setLockScaleRatio(true)
	a.on(a.cells[1], func() {
		if a.lockRatio || a.ratioTarget != 0 {
			t.Fatalf("locking chart 0 changed chart 1: lock=%v target=%v", a.lockRatio, a.ratioTarget)
		}
	})
	a.save()
	if saved := loadSettings(a.file); !saved.Charts[0].LockScaleRatio || saved.Charts[1].LockScaleRatio {
		t.Fatalf("per-chart lock not saved: %+v", saved.Charts)
	}
	a.setActive(1)
	a.setLockScaleRatio(false)
	a.on(a.cells[0], func() {
		if !a.lockRatio || a.ratioTarget <= 0 {
			t.Fatalf("unlocking chart 1 changed chart 0: lock=%v target=%v", a.lockRatio, a.ratioTarget)
		}
	})
	// With 价格坐标 sync on, locking and typing a ratio on one chart reaches the other.
	a.set.Sync.PriceScale = true
	a.setActive(0)
	a.setLockScaleRatio(true)
	ratio := a.ratioTarget
	a.on(a.cells[1], func() {
		if !a.lockRatio || a.ratioTarget != ratio {
			t.Fatalf("synced lock: chart 1 lock=%v target=%v, want true and %v", a.lockRatio, a.ratioTarget, ratio)
		}
	})
	target := ratio * 1.5
	a.setScaleRatio(target)
	a.on(a.cells[1], func() {
		if math.Abs(a.ratioTarget-target) > target*1e-9 || math.Abs(a.scaleRatio()-target) > target*1e-4 {
			t.Fatalf("synced ratio: chart 1 target=%v ratio=%v, want %v", a.ratioTarget, a.scaleRatio(), target)
		}
	})
	a.setActive(0)
	a.setLockScaleRatio(false)
	a.on(a.cells[1], func() {
		if a.lockRatio || a.ratioTarget != 0 {
			t.Fatalf("synced unlock left chart 1 lock=%v target=%v", a.lockRatio, a.ratioTarget)
		}
	})
	saved := loadSettings(a.file)
	if len(saved.Charts) < 2 || saved.Charts[0].LockScaleRatio || saved.Charts[1].LockScaleRatio {
		t.Fatalf("per-chart locks saved wrong: %+v", saved.Charts)
	}
}
