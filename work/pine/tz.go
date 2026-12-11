package pine

// Time zones as Pine names them: an IANA name, a city TradingView knows
// ("New York"), or the chart's own. The database is embedded so that a
// release build reads the same zones on a machine without Go installed.

import (
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

// tzAliases are the city names TradingView accepts besides IANA names.
var tzAliases = map[string]string{
	"new york":    "America/New_York",
	"chicago":     "America/Chicago",
	"los angeles": "America/Los_Angeles",
	"toronto":     "America/Toronto",
	"sao paulo":   "America/Sao_Paulo",
	"london":      "Europe/London",
	"paris":       "Europe/Paris",
	"berlin":      "Europe/Berlin",
	"madrid":      "Europe/Madrid",
	"moscow":      "Europe/Moscow",
	"istanbul":    "Europe/Istanbul",
	"dubai":       "Asia/Dubai",
	"mumbai":      "Asia/Kolkata",
	"kolkata":     "Asia/Kolkata",
	"hong kong":   "Asia/Hong_Kong",
	"shanghai":    "Asia/Shanghai",
	"singapore":   "Asia/Singapore",
	"tokyo":       "Asia/Tokyo",
	"seoul":       "Asia/Seoul",
	"sydney":      "Australia/Sydney",
	"auckland":    "Pacific/Auckland",
}

var tzLoad sync.Map // name to *time.Location, or nil for the chart's own

// pineLoc is the location name stands for: UTC for UTC and GMT, the chart's
// own for an empty name or Exchange, and for a name the database does not
// know (so a script keeps running on the chart's clock).
func pineLoc(name string, chart *time.Location) *time.Location {
	if chart == nil {
		chart = time.UTC
	}
	name = strings.TrimSpace(name)
	switch strings.ToLower(name) {
	case "", "exchange", "chart":
		return chart
	case "utc", "gmt":
		return time.UTC
	}
	if v, ok := tzLoad.Load(name); ok {
		if v == nil {
			return chart
		}
		return v.(*time.Location)
	}
	var loc *time.Location
	if l, err := time.LoadLocation(name); err == nil {
		loc = l
	} else if iana, ok := tzAliases[strings.ToLower(name)]; ok {
		loc, _ = time.LoadLocation(iana)
	}
	tzLoad.Store(name, loc)
	if loc == nil {
		return chart
	}
	return loc
}
