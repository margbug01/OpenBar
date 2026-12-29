// Package priceflash says how a price tick flashes in the watchlist: the
// tick's direction, the part of the price's text that changed, and how long
// the flash lasts.
package priceflash

import "time"

// Duration is how long one price tick's flash lasts.
const Duration = 500 * time.Millisecond

// Direction is the tick from old to new: 1 up, -1 down, 0 unchanged.
func Direction(old, new float64) int {
	switch {
	case new > old:
		return 1
	case new < old:
		return -1
	}
	return 0
}

// Split returns the prefix oldText and newText share, and newText's changed
// suffix. The cut is at a character boundary.
func Split(oldText, newText string) (prefix, suffix string) {
	oldRunes, newRunes := []rune(oldText), []rune(newText)
	i := 0
	for i < len(oldRunes) && i < len(newRunes) && oldRunes[i] == newRunes[i] {
		i++
	}
	cut := len(string(newRunes[:i]))
	return newText[:cut], newText[cut:]
}

// Active reports whether a flash that started at start still runs at now.
// A zero start means no flash.
func Active(start, now time.Time) bool {
	return !start.IsZero() && now.Sub(start) < Duration
}
