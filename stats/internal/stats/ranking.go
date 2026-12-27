package stats

import (
	"cmp"
	"slices"
)

const OtherLabel = "Other"

type Entry struct {
	Label    string
	Bytes    Bytes
	Clients  uint64
	Fraction float64
}

func (e Entry) Other() bool {
	return e.Label == OtherLabel
}

type Fold struct {
	Top        int
	MinClients uint64
}

type Ranking struct {
	entries []Entry
	total   Bytes
}

func NewRanking(in []Entry, fold Fold) Ranking {
	merged := map[string]Entry{}
	for _, e := range in {
		cur := merged[e.Label]
		cur.Label = e.Label
		cur.Bytes += e.Bytes
		cur.Clients += e.Clients
		merged[e.Label] = cur
	}

	other := Entry{Label: OtherLabel}
	var ranked []Entry
	var total Bytes
	for _, e := range merged {
		total += e.Bytes
		if e.Other() || e.Clients < fold.MinClients {
			other.Bytes += e.Bytes
			other.Clients += e.Clients
			continue
		}
		ranked = append(ranked, e)
	}

	slices.SortFunc(ranked, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Label, b.Label))
	})
	if fold.Top > 0 && len(ranked) > fold.Top {
		for _, e := range ranked[fold.Top:] {
			other.Bytes += e.Bytes
			other.Clients += e.Clients
		}
		ranked = ranked[:fold.Top]
	}
	if other.Bytes > 0 || other.Clients > 0 {
		ranked = append(ranked, other)
	}

	for i := range ranked {
		if total > 0 {
			ranked[i].Fraction = float64(ranked[i].Bytes) / float64(total)
		}
	}
	return Ranking{entries: ranked, total: total}
}

func (r Ranking) Entries() []Entry {
	return slices.Clone(r.entries)
}

func (r Ranking) Total() Bytes {
	return r.total
}

func (r Ranking) Largest() Bytes {
	var largest Bytes
	for _, e := range r.entries {
		largest = max(largest, e.Bytes)
	}
	return largest
}
