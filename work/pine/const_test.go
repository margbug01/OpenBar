package pine

import "testing"

// A script's constant stands for what it holds: an input takes one as its
// default and in its options, and a label takes size.small as its size.
func TestConstantStrings(t *testing.T) {
	s, m := run(t, `//@version=6
indicator("x")
MODE = "Historical"
SIZE = size.small
mode = input.string(MODE, "Mode", options = [MODE, "Present"])
label.new(bar_index, close, "a", size = SIZE)
plot(close)
`, closes(1, 2))
	if len(s.Inputs) != 1 || s.Inputs[0].Def != 0 || s.Inputs[0].Options[0] != "Historical" || s.Inputs[0].Options[1] != "Present" {
		t.Fatalf("input %+v", s.Inputs)
	}
	for _, l := range m.Labels() {
		if l.Size != 2 {
			t.Errorf("label size %d, want 2", l.Size)
		}
	}
}

// A constant is a constant only as it is not given another value: one the
// script assigns with := is read as the series it is.
func TestConstantOnlyWhenNotAssigned(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
float len = 2
float width = 3
if bar_index == 1
    len := 4
width := 5
plot(len + width)
`, closes(1, 2, 3))
	checkPlot(t, m, 0, 7, 9, 7) // 2+5, then 4+5, then 2+5 again: len is no var
}
