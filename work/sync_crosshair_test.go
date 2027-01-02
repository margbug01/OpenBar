package main

import "testing"

// Synced crosshairs draw the horizontal line on the other charts too: at
// the same price when the symbol is the same, and at the same height in the
// plot when the markets or price ranges differ.
func TestSyncedCrosshairHorizontalAcrossCharts(t *testing.T) {
	a := layoutApp("2v", [2]string{"ETHUSDT", "1d"})
	a.set.Sync.Crosshair = true
	tt := newTester(a, true)
	defer tt.Close()
	tt.Frame()
	src := a.cells[0]
	r := src.bounds
	tt.MoveTo(testPoint(r.X+src.plotW-80, r.Y+80))
	tt.Frame()
	tt.Frame()
	if a.cross.from != src || a.cross.fy <= 0 || a.cross.fy >= 1 {
		t.Fatalf("crosshair on %v at fraction %v (want source 0)", a.cross.from, a.cross.fy)
	}
	dst := a.cells[1]
	if dst.symbol == src.symbol {
		t.Fatal("test charts should show different symbols")
	}
	wantY := dst.bounds.Y + a.cross.fy*dst.plotH
	img := tt.Image()
	cross := paletteFor(true).cross
	found := false
	for y := int(wantY) - 2; y <= int(wantY)+2 && !found; y++ {
		for x := int(dst.bounds.X) + 4; x < int(dst.bounds.X+dst.plotW)-4; x++ {
			if colorNear(img.At(x, y), cross) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Errorf("no synced horizontal crosshair on the other chart at y %.1f (fraction %.3f)", wantY, a.cross.fy)
	}
}
