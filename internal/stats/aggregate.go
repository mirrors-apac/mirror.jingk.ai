package stats

import "slices"

type Protocol string

const (
	HTTP  Protocol = "http"
	Rsync Protocol = "rsync"
)

type TrafficRow struct {
	Repo     string
	Country  string
	Protocol Protocol
	Bytes    Bytes
	Requests uint64
}

type CountryMachines struct {
	Country  string
	Machines uint64
}

type ReleaseRow struct {
	Distro   string
	Release  string
	Machines uint64
}

type DailyBytes struct {
	Day   Day
	HTTP  Bytes
	Rsync Bytes
}

func (d DailyBytes) Total() Bytes {
	return d.HTTP + d.Rsync
}

type DailyMachines struct {
	Day      Day
	Machines uint64
}

type Aggregate struct {
	Traffic         []TrafficRow
	CountryMachines []CountryMachines
	Releases        []ReleaseRow
	Daily           []DailyBytes
	Machines        []DailyMachines
}

func (a Aggregate) Merge(b Aggregate) Aggregate {
	return Aggregate{
		Traffic:         slices.Concat(a.Traffic, b.Traffic),
		CountryMachines: slices.Concat(a.CountryMachines, b.CountryMachines),
		Releases:        slices.Concat(a.Releases, b.Releases),
		Daily:           mergeDaily(a.Daily, b.Daily),
		Machines:        mergeMachines(a.Machines, b.Machines),
	}
}

func mergeDaily(a, b []DailyBytes) []DailyBytes {
	byDay := map[Day]DailyBytes{}
	for _, d := range slices.Concat(a, b) {
		cur := byDay[d.Day]
		cur.Day = d.Day
		cur.HTTP += d.HTTP
		cur.Rsync += d.Rsync
		byDay[d.Day] = cur
	}
	out := make([]DailyBytes, 0, len(byDay))
	for _, d := range byDay {
		out = append(out, d)
	}
	slices.SortFunc(out, func(x, y DailyBytes) int { return x.Day.Compare(y.Day) })
	return out
}

func mergeMachines(a, b []DailyMachines) []DailyMachines {
	byDay := map[Day]uint64{}
	for _, d := range slices.Concat(a, b) {
		byDay[d.Day] = max(byDay[d.Day], d.Machines)
	}
	out := make([]DailyMachines, 0, len(byDay))
	for day, n := range byDay {
		out = append(out, DailyMachines{Day: day, Machines: n})
	}
	slices.SortFunc(out, func(x, y DailyMachines) int { return x.Day.Compare(y.Day) })
	return out
}

func (a Aggregate) DailyFromTraffic(day Day) Aggregate {
	d := DailyBytes{Day: day}
	for _, row := range a.Traffic {
		switch row.Protocol {
		case Rsync:
			d.Rsync += row.Bytes
		default:
			d.HTTP += row.Bytes
		}
	}
	a.Daily = mergeDaily(nil, []DailyBytes{d})
	return a
}

func (a Aggregate) TotalBytes() Bytes {
	var total Bytes
	for _, row := range a.Traffic {
		total += row.Bytes
	}
	return total
}
