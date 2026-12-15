package stats

import (
	"slices"
	"testing"
	"time"
)

func day(t *testing.T, s string) Day {
	t.Helper()
	d, err := ParseDay(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestBytesString(t *testing.T) {
	cases := map[Bytes]string{
		0:                     "0 B",
		999:                   "999 B",
		1000:                  "1.0 kB",
		1_550_000:             "1.6 MB",
		48_600_000_000_000:    "48.6 TB",
		412_000_000_000_000:   "412.0 TB",
		2_300_000_000_000_000: "2.3 PB",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", uint64(in), got, want)
		}
	}
}

func TestDayOfUsesLocation(t *testing.T) {
	sg, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	utcEvening := time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC)
	if got := DayOf(utcEvening, sg).String(); got != "2026-12-14" {
		t.Errorf("DayOf in Singapore = %s, want 2026-12-14", got)
	}
	if got := DayOf(utcEvening, time.UTC).String(); got != "2026-12-13" {
		t.Errorf("DayOf in UTC = %s, want 2026-12-13", got)
	}
}

func TestDayBoundsFollowLocation(t *testing.T) {
	sg, _ := time.LoadLocation("Asia/Singapore")
	d := day(t, "2026-12-14")
	if got, want := d.Start(sg), time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Start = %s, want %s", got, want)
	}
	if got := d.End(sg).Sub(d.Start(sg)); got != 24*time.Hour {
		t.Errorf("day length = %s, want 24h", got)
	}
}

func TestDayAcrossMonthAndYear(t *testing.T) {
	if got := day(t, "2026-12-31").Next().String(); got != "2027-01-01" {
		t.Errorf("Next = %s", got)
	}
	if got := day(t, "2028-03-01").AddDays(-1).String(); got != "2028-02-29" {
		t.Errorf("leap day = %s", got)
	}
}

func TestParseDayRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "2026-13-01", "14/12/2026", "2026-12-14T00:00:00Z"} {
		if _, err := ParseDay(s); err == nil {
			t.Errorf("ParseDay(%q) succeeded", s)
		}
	}
}

func TestMissingDays(t *testing.T) {
	from, until := day(t, "2026-12-01"), day(t, "2026-12-06")
	closed := []Day{day(t, "2026-12-01"), day(t, "2026-12-03"), day(t, "2026-11-20"), day(t, "2026-12-06")}
	got := MissingDays(closed, from, until)
	want := []Day{day(t, "2026-12-02"), day(t, "2026-12-04"), day(t, "2026-12-05")}
	if !slices.Equal(got, want) {
		t.Errorf("MissingDays = %v, want %v", got, want)
	}
}

func TestMissingDaysNothingToDo(t *testing.T) {
	d := day(t, "2026-12-14")
	if got := MissingDays(nil, d, d); len(got) != 0 {
		t.Errorf("empty window gave %v", got)
	}
	if got := MissingDays(nil, d.Next(), d); len(got) != 0 {
		t.Errorf("inverted window gave %v", got)
	}
}

func TestRangeFirstDay(t *testing.T) {
	today := day(t, "2026-12-14")
	start := day(t, "2026-01-01")
	cases := []struct {
		r    Range
		want string
	}{
		{Last24h, "2026-12-14"},
		{Last30d, "2026-11-15"},
		{Last1y, "2026-01-01"},
		{AllTime, "2026-01-01"},
	}
	for _, c := range cases {
		if got := c.r.FirstDay(today, start).String(); got != c.want {
			t.Errorf("%s FirstDay = %s, want %s", c.r.Slug(), got, c.want)
		}
	}
	if got := Last30d.FirstDay(today, day(t, "2026-12-10")).String(); got != "2026-12-10" {
		t.Errorf("30d clamps to start: got %s", got)
	}
}

func TestRangesAreUniqueAndDefaultIsListed(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Ranges() {
		if seen[r.Slug()] {
			t.Errorf("duplicate range %s", r.Slug())
		}
		seen[r.Slug()] = true
	}
	if !seen[DefaultRange().Slug()] {
		t.Error("default range is not one of Ranges()")
	}
	if !Last24h.Rolling() || Last30d.Rolling() {
		t.Error("only 24h is rolling")
	}
}

func TestRankingFoldsBeyondTop(t *testing.T) {
	r := NewRanking([]Entry{
		{Label: "SG", Bytes: 50, Clients: 100},
		{Label: "MY", Bytes: 30, Clients: 100},
		{Label: "ID", Bytes: 15, Clients: 100},
		{Label: "AU", Bytes: 5, Clients: 100},
	}, Fold{Top: 2})
	got := labels(r.Entries())
	if want := []string{"SG", "MY", OtherLabel}; !slices.Equal(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
	if other := r.Entries()[2]; other.Bytes != 20 || other.Clients != 200 {
		t.Errorf("other = %+v", other)
	}
	if r.Total() != 100 {
		t.Errorf("total = %d", r.Total())
	}
	if f := r.Entries()[0].Fraction; f != 0.5 {
		t.Errorf("SG fraction = %v", f)
	}
}

func TestRankingHidesSmallClientCounts(t *testing.T) {
	r := NewRanking([]Entry{
		{Label: "SG", Bytes: 10, Clients: 500},
		{Label: "US", Bytes: 90, Clients: 3},
	}, Fold{Top: 10, MinClients: 20})
	got := labels(r.Entries())
	if want := []string{"SG", OtherLabel}; !slices.Equal(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
	if r.Entries()[1].Bytes != 90 {
		t.Errorf("a big but identifiable country must still be folded: %+v", r.Entries()[1])
	}
}

func TestRankingMergesDuplicatesAndExistingOther(t *testing.T) {
	r := NewRanking([]Entry{
		{Label: "archlinux", Bytes: 10},
		{Label: "archlinux", Bytes: 5},
		{Label: OtherLabel, Bytes: 7},
		{Label: "alpine", Bytes: 1},
	}, Fold{})
	got := r.Entries()
	if len(got) != 3 || got[0].Label != "archlinux" || got[0].Bytes != 15 {
		t.Fatalf("entries = %+v", got)
	}
	if last := got[len(got)-1]; !last.Other() || last.Bytes != 7 {
		t.Errorf("other must stay last: %+v", last)
	}
}

func TestRankingTiesAreStable(t *testing.T) {
	in := []Entry{{Label: "b", Bytes: 1}, {Label: "a", Bytes: 1}, {Label: "c", Bytes: 1}}
	for range 20 {
		if got := labels(NewRanking(in, Fold{}).Entries()); !slices.Equal(got, []string{"a", "b", "c"}) {
			t.Fatalf("order = %v", got)
		}
	}
}

func TestRankingEmpty(t *testing.T) {
	r := NewRanking(nil, Fold{Top: 5})
	if len(r.Entries()) != 0 || r.Total() != 0 || r.Largest() != 0 {
		t.Errorf("empty ranking = %+v", r)
	}
}

func TestRankingEntriesIsACopy(t *testing.T) {
	r := NewRanking([]Entry{{Label: "a", Bytes: 1}}, Fold{})
	r.Entries()[0].Label = "changed"
	if r.Entries()[0].Label != "a" {
		t.Error("Entries leaked internal slice")
	}
}

func TestFreshness(t *testing.T) {
	limit := 6 * time.Hour
	cases := []struct {
		f      Freshness
		status FreshnessStatus
		lag    string
	}{
		{NewFreshness("arch", 4*time.Minute+20*time.Second, limit), InSync, "4 min"},
		{NewFreshness("debian", 65*time.Minute, limit), InSync, "1 h 05 min"},
		{NewFreshness("alpine", 9*time.Hour+40*time.Minute, limit), Behind, "9 h 40 min"},
		{NewFreshness("mint", 50*time.Hour, limit), Behind, "2 d 2 h"},
		{NewFreshness("clock-skew", -time.Minute, limit), InSync, "0 min"},
		{UnknownFreshness("zorin"), Unknown, "–"},
	}
	for _, c := range cases {
		if c.f.Status() != c.status || c.f.Lag() != c.lag {
			t.Errorf("%s: status %s lag %q, want %s %q", c.f.Repo(), c.f.Status(), c.f.Lag(), c.status, c.lag)
		}
	}
	if NewFreshness("edge", limit, limit).Status() != InSync {
		t.Error("lag equal to the limit is still in sync")
	}
}

func TestMergeCombinesSameDay(t *testing.T) {
	d1, d2 := day(t, "2026-12-13"), day(t, "2026-12-14")
	a := Aggregate{
		Daily:    []DailyBytes{{Day: d2, HTTP: 5}, {Day: d1, HTTP: 1}},
		Machines: []DailyMachines{{Day: d1, Machines: 10}},
	}
	b := Aggregate{
		Daily:    []DailyBytes{{Day: d2, Rsync: 3}},
		Machines: []DailyMachines{{Day: d1, Machines: 4}, {Day: d2, Machines: 7}},
	}
	m := a.Merge(b)
	if want := []DailyBytes{{Day: d1, HTTP: 1}, {Day: d2, HTTP: 5, Rsync: 3}}; !slices.Equal(m.Daily, want) {
		t.Errorf("daily = %+v, want %+v", m.Daily, want)
	}
	if want := []DailyMachines{{Day: d1, Machines: 10}, {Day: d2, Machines: 7}}; !slices.Equal(m.Machines, want) {
		t.Errorf("machines = %+v, want %+v", m.Machines, want)
	}
}

func TestDailyFromTrafficSplitsProtocols(t *testing.T) {
	d := day(t, "2026-12-14")
	a := Aggregate{Traffic: []TrafficRow{
		{Protocol: HTTP, Bytes: 10}, {Protocol: Rsync, Bytes: 4}, {Protocol: "unknown", Bytes: 1},
	}}.DailyFromTraffic(d)
	if want := []DailyBytes{{Day: d, HTTP: 11, Rsync: 4}}; !slices.Equal(a.Daily, want) {
		t.Errorf("daily = %+v", a.Daily)
	}
	if a.TotalBytes() != 15 {
		t.Errorf("total = %d", a.TotalBytes())
	}
}

func TestNewSnapshot(t *testing.T) {
	d1, d2 := day(t, "2026-12-13"), day(t, "2026-12-14")
	a := Aggregate{
		Traffic: []TrafficRow{
			{Repo: "archlinux", Country: "SG", Protocol: HTTP, Bytes: 600, Requests: 6},
			{Repo: "archlinux", Country: "MY", Protocol: Rsync, Bytes: 300, Requests: 1},
			{Repo: "alpine", Country: "SG", Protocol: HTTP, Bytes: 100, Requests: 2},
			{Repo: "alpine", Country: "US", Protocol: HTTP, Bytes: 50, Requests: 1},
		},
		CountryMachines: []CountryMachines{{"SG", 40}, {"MY", 30}, {"US", 2}},
		Releases: []ReleaseRow{
			{"Fedora", "43", 60}, {"Fedora", "42", 30}, {"Fedora", "41", 6}, {"Fedora", "40", 4},
			{"Alpine", "3.23", 5},
		},
		Daily:    []DailyBytes{{Day: d1, HTTP: 300}, {Day: d2, HTTP: 450, Rsync: 300}},
		Machines: []DailyMachines{{Day: d1, Machines: 10}, {Day: d2, Machines: 13}},
	}
	fresh := []Freshness{UnknownFreshness("zorin"), NewFreshness("b", time.Hour, time.Hour*6), NewFreshness("a", time.Minute, time.Hour)}
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	p := Policy{Countries: Fold{Top: 5, MinClients: 20}, Repos: Fold{Top: 5}, Distros: 5, ReleasesPerDistro: 2}

	s := NewSnapshot(Last30d, a, fresh, d1, at, p)

	if s.Totals != (Totals{Bytes: 1050, HTTP: 750, Rsync: 300, Requests: 10}) {
		t.Errorf("totals = %+v", s.Totals)
	}
	if s.Machines != 12 {
		t.Errorf("machines = %d, want rounded average 12", s.Machines)
	}
	if got := labels(s.Countries.Entries()); !slices.Equal(got, []string{"SG", "MY", OtherLabel}) {
		t.Errorf("countries = %v", got)
	}
	if got := labels(s.Repos.Entries()); !slices.Equal(got, []string{"archlinux", "alpine"}) {
		t.Errorf("repos = %v", got)
	}
	if len(s.Releases) != 2 || s.Releases[0].Distro != "Fedora" {
		t.Fatalf("releases = %+v", s.Releases)
	}
	fedora := s.Releases[0].Releases
	if len(fedora) != 3 || fedora[0].Release != "43" || fedora[2].Release != OtherLabel || fedora[2].Machines != 10 {
		t.Errorf("fedora = %+v", fedora)
	}
	if fedora[0].Fraction != 0.6 {
		t.Errorf("fedora 43 fraction = %v", fedora[0].Fraction)
	}
	if got := []string{s.Freshness[0].Repo(), s.Freshness[1].Repo(), s.Freshness[2].Repo()}; !slices.Equal(got, []string{"a", "b", "zorin"}) {
		t.Errorf("freshness order = %v", got)
	}
	if s.InSync() != 2 {
		t.Errorf("in sync = %d", s.InSync())
	}
	if peak := s.PeakDay(); peak.Day != d2 || peak.Total() != 750 {
		t.Errorf("peak = %+v", peak)
	}
}

func TestNewSnapshotEmpty(t *testing.T) {
	s := NewSnapshot(Last24h, Aggregate{}, nil, Day{}, time.Time{}, DefaultPolicy())
	if s.Totals != (Totals{}) || s.Machines != 0 || len(s.Countries.Entries()) != 0 || s.InSync() != 0 {
		t.Errorf("empty snapshot = %+v", s)
	}
}

func labels(entries []Entry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Label)
	}
	return out
}
