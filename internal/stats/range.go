package stats

import "time"

type Range struct {
	slug  string
	label string
	days  int
}

var (
	Last24h = Range{slug: "24h", label: "24 hours", days: 1}
	Last30d = Range{slug: "30d", label: "30 days", days: 30}
	Last1y  = Range{slug: "1y", label: "1 year", days: 365}
	AllTime = Range{slug: "all", label: "All time"}
)

func Ranges() []Range {
	return []Range{Last24h, Last30d, Last1y, AllTime}
}

func DefaultRange() Range {
	return Last30d
}

func (r Range) Slug() string {
	return r.slug
}

func (r Range) Label() string {
	return r.label
}

func (r Range) Rolling() bool {
	return r == Last24h
}

func (r Range) Window(now time.Time) (time.Time, time.Time) {
	return now.Add(-24 * time.Hour), now
}

func (r Range) FirstDay(today, start Day) Day {
	if r.days == 0 {
		return start
	}
	return Later(start, today.AddDays(-(r.days - 1)))
}
