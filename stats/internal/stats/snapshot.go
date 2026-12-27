package stats

import (
	"cmp"
	"slices"
	"time"
)

type Policy struct {
	Countries         Fold
	Repos             Fold
	Distros           int
	ReleasesPerDistro int
}

func DefaultPolicy() Policy {
	return Policy{
		Countries:         Fold{Top: 10, MinClients: 20},
		Repos:             Fold{Top: 10},
		Distros:           6,
		ReleasesPerDistro: 3,
	}
}

type ReleaseShare struct {
	Release  string
	Machines uint64
	Fraction float64
}

type DistroReleases struct {
	Distro   string
	Machines uint64
	Releases []ReleaseShare
}

type Totals struct {
	Bytes    Bytes
	HTTP     Bytes
	Rsync    Bytes
	Requests uint64
}

type Snapshot struct {
	Range       Range
	GeneratedAt time.Time
	Since       Day
	Totals      Totals
	Machines    uint64
	Countries   Ranking
	Repos       Ranking
	Releases    []DistroReleases
	Freshness   []Freshness
	Daily       []DailyBytes
}

func NewSnapshot(r Range, a Aggregate, fresh []Freshness, since Day, at time.Time, p Policy) Snapshot {
	return Snapshot{
		Range:       r,
		GeneratedAt: at,
		Since:       since,
		Totals:      totals(a.Traffic),
		Machines:    averageMachines(a.Machines),
		Countries:   NewRanking(countryEntries(a), p.Countries),
		Repos:       NewRanking(repoEntries(a.Traffic), p.Repos),
		Releases:    distroReleases(a.Releases, p.Distros, p.ReleasesPerDistro),
		Freshness:   sortedFreshness(fresh),
		Daily:       slices.Clone(a.Daily),
	}
}

func (s Snapshot) InSync() int {
	n := 0
	for _, f := range s.Freshness {
		if f.Status() == InSync {
			n++
		}
	}
	return n
}

func (s Snapshot) PeakDay() DailyBytes {
	var peak DailyBytes
	for _, d := range s.Daily {
		if d.Total() > peak.Total() {
			peak = d
		}
	}
	return peak
}

func totals(rows []TrafficRow) Totals {
	var t Totals
	for _, row := range rows {
		t.Bytes += row.Bytes
		t.Requests += row.Requests
		if row.Protocol == Rsync {
			t.Rsync += row.Bytes
		} else {
			t.HTTP += row.Bytes
		}
	}
	return t
}

func averageMachines(days []DailyMachines) uint64 {
	if len(days) == 0 {
		return 0
	}
	var sum uint64
	for _, d := range days {
		sum += d.Machines
	}
	return (sum + uint64(len(days))/2) / uint64(len(days))
}

func countryEntries(a Aggregate) []Entry {
	clients := map[string]uint64{}
	for _, c := range a.CountryMachines {
		clients[c.Country] += c.Machines
	}
	bytes := map[string]Bytes{}
	for _, row := range a.Traffic {
		bytes[row.Country] += row.Bytes
	}
	entries := make([]Entry, 0, len(bytes))
	for country, b := range bytes {
		entries = append(entries, Entry{Label: country, Bytes: b, Clients: clients[country]})
	}
	return entries
}

func repoEntries(rows []TrafficRow) []Entry {
	entries := make([]Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, Entry{Label: row.Repo, Bytes: row.Bytes})
	}
	return entries
}

func distroReleases(rows []ReleaseRow, distros, perDistro int) []DistroReleases {
	byDistro := map[string]map[string]uint64{}
	for _, row := range rows {
		if byDistro[row.Distro] == nil {
			byDistro[row.Distro] = map[string]uint64{}
		}
		byDistro[row.Distro][row.Release] += row.Machines
	}

	out := make([]DistroReleases, 0, len(byDistro))
	for distro, releases := range byDistro {
		d := DistroReleases{Distro: distro}
		for release, n := range releases {
			d.Machines += n
			d.Releases = append(d.Releases, ReleaseShare{Release: release, Machines: n})
		}
		if d.Machines == 0 {
			continue
		}
		slices.SortFunc(d.Releases, func(a, b ReleaseShare) int {
			return cmp.Or(cmp.Compare(b.Machines, a.Machines), cmp.Compare(b.Release, a.Release))
		})
		if perDistro > 0 && len(d.Releases) > perDistro {
			rest := ReleaseShare{Release: OtherLabel}
			for _, r := range d.Releases[perDistro:] {
				rest.Machines += r.Machines
			}
			d.Releases = append(d.Releases[:perDistro], rest)
		}
		for i := range d.Releases {
			d.Releases[i].Fraction = float64(d.Releases[i].Machines) / float64(d.Machines)
		}
		out = append(out, d)
	}

	slices.SortFunc(out, func(a, b DistroReleases) int {
		return cmp.Or(cmp.Compare(b.Machines, a.Machines), cmp.Compare(a.Distro, b.Distro))
	})
	if distros > 0 && len(out) > distros {
		out = out[:distros]
	}
	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func sortedFreshness(in []Freshness) []Freshness {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b Freshness) int {
		return cmp.Or(
			cmp.Compare(boolRank(a.status == Unknown), boolRank(b.status == Unknown)),
			cmp.Compare(a.lag, b.lag),
			cmp.Compare(a.repo, b.repo),
		)
	})
	return out
}
