package pine

import "testing"

// TradingView's window functions read the last length values that exist,
// walking past a hole rather than going na: ta.sma, ta.stdev, math.sum and
// their family.
func TestWindowsWalkPastHoles(t *testing.T) {
	const src = `//@version=6
indicator("Holes")
s = bar_index == 1 ? na : close
plot(ta.sma(s, 2))
plot(math.sum(s, 2))
plot(ta.stdev(s, 2))
plot(ta.median(s, 2))
path = bar_index == 1 ? na : close
plot(ta.range(path, 2))
`
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, na, na, 2)
	checkPlot(t, m, 1, na, na, 4)
	checkPlot(t, m, 2, na, na, 1)
	checkPlot(t, m, 3, na, na, 2)
	checkPlot(t, m, 4, na, na, 2)
}

// ta.ema gives na on a missing bar but leaves the average where it was, and
// seeds from the mean of the first length values that exist.
func TestSmoothingHoldsThroughHoles(t *testing.T) {
	const src = `//@version=6
indicator("Ema")
s = bar_index == 1 ? na : close
plot(ta.ema(s, 2))
`
	_, m := run(t, src, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, na, na, 2, 2.0/3*4+1.0/3*2)
}

// ta.wma is na until length bars have passed, then a hole holds the value
// before it.
func TestWmaForwardFillsHoles(t *testing.T) {
	const src = `//@version=6
indicator("Wma")
s = bar_index == 1 ? na : close
plot(ta.wma(s, 3))
`
	_, m := run(t, src, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, na, na, 2, 19.0/6)
}

// ta.highest takes as many values as exist once length bars have passed, and
// the bars forms count chart bars, so the offset may pass length.
func TestHighestOverHoles(t *testing.T) {
	const src = `//@version=6
indicator("High")
s = bar_index == 1 ? na : close
plot(ta.highest(s, 2))
plot(ta.lowest(s, 2))
plot(ta.highestbars(s, 2))
`
	_, m := run(t, src, closes(5, 9, 2, 7))
	checkPlot(t, m, 0, na, 5, 5, 7)
	checkPlot(t, m, 1, na, 5, 2, 2)
	checkPlot(t, m, 2, na, -1, -2, 0)
}

// ta.cum is na on a missing bar while the total carries on.
func TestCumCarriesThroughHoles(t *testing.T) {
	const src = `//@version=6
indicator("Cum")
s = bar_index == 1 ? na : close
plot(ta.cum(s))
`
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, 1, na, 4)
}

// ta.percentrank reads a missing current value as 0, and counts a missing
// past value as not at or below the current one.
func TestPercentrankOverHoles(t *testing.T) {
	const src = `//@version=6
indicator("Rank")
s = bar_index == 1 ? na : close
plot(ta.percentrank(s, 3))
`
	_, m := run(t, src, closes(1, 2, 3, 4))
	// bar 3: the previous bars are 1, na, 3; only 1 and 3 are at or below 4.
	checkPlot(t, m, 0, na, na, 50, 50)
}

// ta.correlation follows its reference code, each moving average over its
// own values that exist.
func TestCorrelationOverHoles(t *testing.T) {
	const src = `//@version=6
indicator("Corr")
x = bar_index == 1 ? na : close
plot(ta.correlation(x, nz(x, 0) * 2, 2))
`
	_, m := run(t, src, closes(1, 2, 3))
	// At bar 2: x = [1, 3], y = [0, 6], x*y = [2, 18]; the covariance is 4
	// over stdev(x) 1 and stdev(y) 3.
	checkPlot(t, m, 0, na, na, 4.0/3)
}
