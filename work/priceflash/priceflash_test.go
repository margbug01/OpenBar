package priceflash

import (
	"testing"
	"time"
)

func TestDirection(t *testing.T) {
	for _, c := range []struct {
		old, new float64
		want     int
	}{{1, 2, 1}, {2, 1, -1}, {1, 1, 0}} {
		if got := Direction(c.old, c.new); got != c.want {
			t.Errorf("Direction(%v, %v) = %d, want %d", c.old, c.new, got, c.want)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		old, new, prefix, suffix string
	}{
		{"1,234.50", "1,235.50", "1,23", "5.50"},
		{"1,234.50", "1,234.90", "1,234.", "90"},
		{"1,234.50", "9,999.99", "", "9,999.99"},
		{"—", "1,234.50", "", "1,234.50"},
		{"1,234.50", "1,234.50", "1,234.50", ""},
	} {
		prefix, suffix := Split(c.old, c.new)
		if prefix != c.prefix || suffix != c.suffix {
			t.Errorf("Split(%q, %q) = %q, %q; want %q, %q", c.old, c.new, prefix, suffix, c.prefix, c.suffix)
		}
	}
}

func TestActive(t *testing.T) {
	start := time.Unix(100, 0)
	if Active(time.Time{}, start) {
		t.Error("no flash reported active")
	}
	if !Active(start, start.Add(Duration-1)) {
		t.Error("flash not active before its duration")
	}
	if Active(start, start.Add(Duration)) {
		t.Error("flash active at its duration")
	}
}
