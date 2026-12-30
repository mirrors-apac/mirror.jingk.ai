package collect

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/vm"
)

type call struct {
	query string
	at    time.Time
}

type fakeQuerier struct {
	calls   []call
	results map[string][]vm.Sample
	fail    string
}

func (f *fakeQuerier) Query(ctx context.Context, q string, at time.Time) ([]vm.Sample, error) {
	f.calls = append(f.calls, call{q, at})
	if f.fail != "" && strings.Contains(q, f.fail) {
		return nil, errors.New("boom")
	}
	for prefix, samples := range f.results {
		if strings.HasPrefix(q, prefix) {
			return samples, nil
		}
	}
	return nil, nil
}

func sample(v float64, labels ...string) vm.Sample {
	m := map[string]string{}
	for i := 0; i+1 < len(labels); i += 2 {
		m[labels[i]] = labels[i+1]
	}
	return vm.Sample{Labels: m, Value: v}
}

func testQueries() Queries {
	return Queries{
		Bytes:           "bytes[$window]",
		Requests:        "requests[$window]",
		Machines:        "machines[$window]",
		CountryMachines: "countries[$window]",
		Releases:        "releases[$window]",
		SinceSync:       "since",
		Late:            "late", About: "about",
	}
}

func TestDayQueriesWholeLocalDay(t *testing.T) {
	sg, _ := time.LoadLocation("Asia/Singapore")
	f := &fakeQuerier{}
	c := NewCollector(f, testQueries(), sg)
	d, _ := stats.ParseDay("2026-12-14")

	if _, err := c.Day(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 5 {
		t.Fatalf("calls = %d", len(f.calls))
	}
	wantAt := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	for _, c := range f.calls {
		if !strings.HasSuffix(c.query, "[86400s]") {
			t.Errorf("query %q does not cover one day", c.query)
		}
		if !c.at.Equal(wantAt) {
			t.Errorf("evaluated at %s, want end of the Singapore day %s", c.at, wantAt)
		}
	}
}

func TestWindowBuildsAggregate(t *testing.T) {
	f := &fakeQuerier{results: map[string][]vm.Sample{
		"bytes": {
			sample(1000.4, "repo", "archlinux", "country", "sg", "protocol", "http"),
			sample(500, "repo", "archlinux", "country", "SG", "protocol", "rsync"),
			sample(0, "repo", "alpine", "country", "MY", "protocol", "http"),
			sample(-3, "repo", "alpine", "country", "MY", "protocol", "rsync"),
			sample(20, "country", "JP", "protocol", "http"),
		},
		"requests": {
			sample(10, "repo", "archlinux", "country", "SG", "protocol", "http"),
			sample(2, "repo", "fedora", "country", "AU", "protocol", "http"),
		},
		"machines":  {sample(41.6)},
		"countries": {sample(30, "country", "sg"), sample(11, "country", "MY")},
		"releases":  {sample(12, "distro", "Fedora", "release", "43")},
	}}
	c := NewCollector(f, testQueries(), time.UTC)
	d, _ := stats.ParseDay("2026-12-14")
	from := d.Start(time.UTC)

	a, err := c.Window(context.Background(), d, from, from.Add(6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(f.calls[0].query, "[21600s]") {
		t.Errorf("window = %q", f.calls[0].query)
	}

	slices.SortFunc(a.Traffic, func(x, y stats.TrafficRow) int {
		return strings.Compare(x.Repo+x.Country+string(x.Protocol), y.Repo+y.Country+string(y.Protocol))
	})
	want := []stats.TrafficRow{
		{Repo: "archlinux", Country: "SG", Protocol: stats.HTTP, Bytes: 1000, Requests: 10},
		{Repo: "archlinux", Country: "SG", Protocol: stats.Rsync, Bytes: 500},
		{Repo: "fedora", Country: "AU", Protocol: stats.HTTP, Requests: 2},
		{Repo: "unknown", Country: "JP", Protocol: stats.HTTP, Bytes: 20},
	}
	if !slices.Equal(a.Traffic, want) {
		t.Errorf("traffic =\n%+v\nwant\n%+v", a.Traffic, want)
	}
	if want := []stats.DailyBytes{{Day: d, HTTP: 1020, Rsync: 500}}; !slices.Equal(a.Daily, want) {
		t.Errorf("daily = %+v", a.Daily)
	}
	if want := []stats.DailyMachines{{Day: d, Machines: 42}}; !slices.Equal(a.Machines, want) {
		t.Errorf("machines = %+v", a.Machines)
	}
	if want := []stats.CountryMachines{{Country: "SG", Machines: 30}, {Country: "MY", Machines: 11}}; !slices.Equal(a.CountryMachines, want) {
		t.Errorf("country machines = %+v", a.CountryMachines)
	}
	if want := []stats.ReleaseRow{{Distro: "Fedora", Release: "43", Machines: 12}}; !slices.Equal(a.Releases, want) {
		t.Errorf("releases = %+v", a.Releases)
	}
}

func TestWindowNamesTheDaysItCovers(t *testing.T) {
	sg, _ := time.LoadLocation("Asia/Singapore")
	day, _ := stats.ParseDay("2026-12-14")
	queries := testQueries()
	queries.Machines = `machines{day=~"$days"}[$window]`
	for name, tc := range map[string]struct {
		from, to time.Time
		want     string
	}{
		"closed day":    {day.Start(sg), day.End(sg), `{day=~"2026-12-14"}`},
		"last 24 hours": {day.Start(sg).Add(-9 * time.Hour), day.Start(sg).Add(15 * time.Hour), `{day=~"2026-12-13|2026-12-14"}`},
	} {
		f := &fakeQuerier{}
		if _, err := NewCollector(f, queries, sg).Window(context.Background(), day, tc.from, tc.to); err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(f.calls, func(c call) bool { return strings.Contains(c.query, tc.want) }) {
			t.Errorf("%s: no query names %s", name, tc.want)
		}
	}
}

func TestWindowRejectsEmptyWindow(t *testing.T) {
	c := NewCollector(&fakeQuerier{}, testQueries(), time.UTC)
	now := time.Now()
	if _, err := c.Window(context.Background(), stats.DayOf(now, time.UTC), now, now); err == nil {
		t.Error("empty window accepted")
	}
}

func TestWindowNamesFailingQuery(t *testing.T) {
	c := NewCollector(&fakeQuerier{fail: "releases"}, testQueries(), time.UTC)
	d, _ := stats.ParseDay("2026-12-14")
	_, err := c.Day(context.Background(), d)
	if err == nil || !strings.Contains(err.Error(), "releases") {
		t.Errorf("err = %v", err)
	}
}

func TestFreshness(t *testing.T) {
	f := &fakeQuerier{results: map[string][]vm.Sample{
		"since": {sample(7200, "mirror", "lyx"), sample(120, "mirror", "alpine")},
		"late":  {sample(0, "mirror", "lyx"), sample(1, "mirror", "alpine")},
		"about": {sample(1, "mirror", "alpine", "coverage", "partial", "keeps", "x86_64,aarch64", "listed", "https://mirrors.alpinelinux.org/"), sample(1, "mirror", "lyx", "listed", "javascript:alert(1)")},
	}}
	got, err := NewCollector(f, testQueries(), time.UTC).Freshness(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Repo() != "lyx" || got[0].Status() != stats.InSync || got[1].Status() != stats.Behind || got[1].Lag() != "2 min" {
		t.Errorf("freshness = %+v", got)
	}
	if c := got[1].Coverage(); c.String() != "Partial" || strings.Join(c.Keeps(), " ") != "x86_64 aarch64" {
		t.Errorf("alpine covers %+v", c)
	}
	if got[1].Listing() != "https://mirrors.alpinelinux.org/" || got[0].Listing() != "" {
		t.Errorf("listings = %q, %q", got[1].Listing(), got[0].Listing())
	}
	if c := got[0].Coverage(); c.String() != "" {
		t.Errorf("a mirror the operator says nothing about must not claim to be full: %+v", c)
	}
}

func TestDefaultQueriesUseWindow(t *testing.T) {
	q := DefaultQueries()
	for name, s := range map[string]string{"bytes": q.Bytes, "requests": q.Requests, "machines": q.Machines, "countries": q.CountryMachines, "releases": q.Releases} {
		if !strings.Contains(s, windowPlaceholder) {
			t.Errorf("%s query has no %s placeholder", name, windowPlaceholder)
		}
	}
}
