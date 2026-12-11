package pine

import (
	"math"
	"strconv"
	"strings"
)

// textAt is the text an argument holds, "" for one that is not text.
func textAt(v cx, m *Machine) string {
	if v.k != kStr {
		return ""
	}
	return v.s(m)
}

// strPair is str.startswith and str.endswith.
func strPair(f func(s, sub string) bool) *bfn {
	return &bfn{params: []string{"source", "str"}, pure: true, compile: func(c *compiler, a []cx, x *callX) (cx, error) {
		if !given(a[0]) || !given(a[1]) || a[0].k != kStr || a[1].k != kStr {
			return cx{}, errAt(x.t, "%s 要两段文字", x.fn)
		}
		return numX(func(m *Machine) float64 { return boolF(f(a[0].s(m), a[1].s(m))) }), nil
	}}
}

// strReplace is str.replace and str.replace_all: the occurrence-th one, counted
// from zero as TradingView counts it, or every one for str.replace_all.
func strReplace(a []cx, x *callX, name string, all bool) (cx, error) {
	if len(a) < 3 || !given(a[0]) || !given(a[1]) || !given(a[2]) || a[0].k != kStr || a[1].k != kStr || a[2].k != kStr {
		return cx{}, errAt(x.t, "%s 要三段文字", name)
	}
	occurrence := cx{k: kMissing}
	if len(a) == 4 {
		occurrence = a[3]
	}
	return cx{k: kStr, s: func(m *Machine) string {
		src, tgt, rep := a[0].s(m), a[1].s(m), a[2].s(m)
		if tgt == "" {
			return src
		}
		if all {
			return strings.ReplaceAll(src, tgt, rep)
		}
		at := 0
		if given(occurrence) {
			if v := occurrence.f(m); !math.IsNaN(v) {
				at = int(math.Round(v))
			}
		}
		if at < 0 {
			return src
		}
		from, seen := 0, 0
		for {
			j := strings.Index(src[from:], tgt)
			if j < 0 {
				return src
			}
			if seen == at {
				return src[:from+j] + rep + src[from+j+len(tgt):]
			}
			seen++
			from += j + len(tgt)
		}
	}}, nil
}

// replacePattern fills {j,number,p} with the j-th argument under the pattern p.
func replacePattern(s string, j int, v cx, m *Machine) string {
	if v.k != kFloat {
		return s
	}
	prefix := "{" + strconv.Itoa(j) + ",number,"
	for {
		at := strings.Index(s, prefix)
		if at < 0 {
			return s
		}
		rest := s[at+len(prefix):]
		closing := strings.IndexByte(rest, '}')
		if closing < 0 {
			return s
		}
		s = s[:at] + formatNum(v.f(m), rest[:closing], m.tick()) + rest[closing+1:]
	}
}

// The time formats Pine writes, as Go's reference date reads them.
var pineLayouts = strings.NewReplacer(
	"yyyy", "2006", "yy", "06", "MMM", "Jan", "MM", "01", "dd", "02",
	"HH", "15", "hh", "03", "mm", "04", "ss", "05", "SSS", "000",
)

func pineLayout(f string) string { return pineLayouts.Replace(f) }
