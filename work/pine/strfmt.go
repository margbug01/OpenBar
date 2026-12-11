package pine

import (
	"math"
	"strconv"
	"strings"
)

// This file comes from this project's own upstream (MIT, margbug01/OpenBar
// 0.12.x, work/pine/strfmt.go there), so numbers print as TradingView prints
// them.

// plainDigits is how many fraction digits a number prints with when it needs
// rounding at all: TradingView stops at ten.
const plainDigits = 10

// maxString is how long a string a script may build: str.repeat with a bad
// count would otherwise ask for a gigabyte a bar.
const maxString = 1 << 20

// echo is s n times, sep between them, a count that no longer fits maxString
// stopping the script.
func echo(m *Machine, s string, n int, sep string) string {
	if n <= 0 {
		return ""
	}
	if per := len(s) + len(sep); per > 0 && n > maxString/per {
		m.runErr("str.repeat 要拼 %d 段，超过 %d 个字符了", n, maxString)
	}
	if sep == "" {
		return strings.Repeat(s, n)
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = s
	}
	return strings.Join(parts, sep)
}

// exponentFrom is where TradingView switches to an exponent, as JavaScript does.
const exponentFrom = 1e21

// formatNum writes a number as str.tostring does: the decimals a pattern asks
// for, format.mintick, format.percent, format.volume, or the shortest digits
// that read back as the same value.
func formatNum(x float64, pattern string, tick float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "NaN"
	}
	if x == 0 {
		x = 0 // -0 too, which would print as -0.00
	}
	// The constants read "format.volume" in a script but arrive as "volume".
	pattern = strings.TrimPrefix(pattern, "format.")
	switch pattern {
	case "", "inherit":
		return plainNum(x)
	case "volume":
		return volumeNum(x)
	}
	minDigits, maxDigits, suffix := digitStyle(pattern, tick)
	text := trimZeros(strconvFloat(x, maxDigits), maxDigits-minDigits)
	if text == "-0" {
		text = "0"
	}
	return text + suffix
}

// plainNum is a number with no pattern: its shortest digits, at most ten of
// them after the point, and an exponent from 1e21 on.
func plainNum(x float64) string {
	if x == 0 {
		return "0" // also -0
	}
	if math.Abs(x) >= exponentFrom {
		return exponentText(x)
	}
	text := strconvFloat(x, -1)
	if dot := strings.IndexByte(text, '.'); dot >= 0 && len(text)-dot-1 > plainDigits {
		text = strconvFloat(x, plainDigits)
	}
	return text
}

// volumeNum is format.volume: whole numbers below 1000, then K, M, B and T with
// up to three decimals. The suffix is chosen before rounding, so 999999.9 is
// "1000K" and 1e15 is "1000T".
func volumeNum(x float64) string {
	magnitude := math.Abs(x)
	var scale float64
	var suffix string
	switch {
	case magnitude >= 1e12:
		scale, suffix = 1e12, "T"
	case magnitude >= 1e9:
		scale, suffix = 1e9, "B"
	case magnitude >= 1e6:
		scale, suffix = 1e6, "M"
	case magnitude >= 1e3:
		scale, suffix = 1e3, "K"
	default:
		return trimZeros(strconvFloat(math.Round(x), 0), 0)
	}
	scaled := math.Round(x/scale*1000) / 1000
	return trimZeros(strconvFloat(scaled, 3), 3) + suffix
}

// digitStyle is a pattern's fraction digits: the 0s after the point are kept,
// the #s are the ones a trailing zero may fill, and either may be dropped
// again. format.mintick follows the tick, format.percent adds a %.
func digitStyle(pattern string, tick float64) (minDigits, maxDigits int, suffix string) {
	switch pattern {
	case "mintick":
		if tick > 0 && !math.IsNaN(tick) && !math.IsInf(tick, 0) {
			digits := max(0, int(math.Ceil(-math.Log10(tick)-1e-9)))
			return digits, digits, ""
		}
		return 2, 2, ""
	case "percent":
		return 2, 2, "%"
	}
	dot := strings.IndexByte(pattern, '.')
	if dot < 0 {
		return 0, 0, ""
	}
	for _, c := range pattern[dot+1:] {
		switch c {
		case '0':
			minDigits++
			maxDigits++
		case '#':
			maxDigits++
		}
	}
	return minDigits, maxDigits, ""
}

// trimZeros drops up to n trailing zeros of the fraction, then a bare point.
func trimZeros(text string, n int) string {
	if !strings.Contains(text, ".") {
		return text
	}
	for range n {
		if !strings.HasSuffix(text, "0") {
			break
		}
		text = text[:len(text)-1]
	}
	return strings.TrimSuffix(text, ".")
}

func strconvFloat(x float64, digits int) string {
	return strconv.FormatFloat(x, 'f', digits, 64)
}

// exponentText is the 'E' form without Go's plus sign and leading zeros, as
// JavaScript writes it (1E21).
func exponentText(x float64) string {
	text := strconv.FormatFloat(x, 'e', -1, 64)
	parts := strings.SplitN(text, "e", 2)
	if len(parts) != 2 {
		return text
	}
	exponent := strings.TrimLeft(strings.TrimPrefix(parts[1], "+"), "0")
	if exponent == "" {
		exponent = "0"
	}
	return parts[0] + "E" + exponent
}
