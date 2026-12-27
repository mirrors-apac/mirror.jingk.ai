package stats

import (
	"slices"
	"time"
)

const dayLayout = "2006-01-02"

type Day struct {
	date time.Time
}

func DayOf(t time.Time, loc *time.Location) Day {
	y, m, d := t.In(loc).Date()
	return Day{date: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func DayFromDate(t time.Time) Day {
	return DayOf(t, time.UTC)
}

func ParseDay(s string) (Day, error) {
	t, err := time.Parse(dayLayout, s)
	if err != nil {
		return Day{}, err
	}
	return Day{date: t}, nil
}

func (d Day) String() string {
	return d.date.Format(dayLayout)
}

func (d Day) Date() time.Time {
	return d.date
}

func (d Day) Start(loc *time.Location) time.Time {
	y, m, day := d.date.Date()
	return time.Date(y, m, day, 0, 0, 0, 0, loc)
}

func (d Day) End(loc *time.Location) time.Time {
	return d.Next().Start(loc)
}

func (d Day) Next() Day {
	return d.AddDays(1)
}

func (d Day) AddDays(n int) Day {
	return Day{date: d.date.AddDate(0, 0, n)}
}

func (d Day) Before(o Day) bool {
	return d.date.Before(o.date)
}

func (d Day) Compare(o Day) int {
	return d.date.Compare(o.date)
}

func Later(a, b Day) Day {
	if a.Before(b) {
		return b
	}
	return a
}

func MissingDays(closed []Day, from, until Day) []Day {
	done := make(map[Day]struct{}, len(closed))
	for _, d := range closed {
		done[d] = struct{}{}
	}
	var missing []Day
	for d := from; d.Before(until); d = d.Next() {
		if _, ok := done[d]; !ok {
			missing = append(missing, d)
		}
	}
	return missing
}

func SortDays(days []Day) {
	slices.SortFunc(days, Day.Compare)
}
