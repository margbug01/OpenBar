// Package colorchange gives a change's number its color: the theme's green
// above zero, its red below, and its grey at zero. It does not follow the
// chart's candle or ink colors.
package colorchange

import mygostyle "github.com/egoist/mygo/style"

// Color is v's color. dark picks the dark theme's green and red.
func Color(v float64, dark bool) mygostyle.Color {
	switch {
	case v > 0:
		if dark {
			return mygostyle.Hex("#26a69a")
		}
		return mygostyle.Hex("#089981")
	case v < 0:
		if dark {
			return mygostyle.Hex("#ef5350")
		}
		return mygostyle.Hex("#f23645")
	}
	return mygostyle.Hex("#787b86")
}
