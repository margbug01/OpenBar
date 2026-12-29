package colorchange

import (
	"testing"

	mygostyle "github.com/egoist/mygo/style"
)

func TestColor(t *testing.T) {
	cases := []struct {
		v    float64
		dark bool
		want string
	}{
		{0.5, true, "#26a69a"},
		{-0.5, true, "#ef5350"},
		{0, true, "#787b86"},
		{0.5, false, "#089981"},
		{-0.5, false, "#f23645"},
		{0, false, "#787b86"},
	}
	for _, c := range cases {
		if got := Color(c.v, c.dark); got != mygostyle.Hex(c.want) {
			t.Errorf("Color(%v, %v) = %+v, want %s", c.v, c.dark, got, c.want)
		}
	}
}
