package render

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mirrors-apac/mirror-stats/internal/geo"
	"github.com/mirrors-apac/mirror-stats/internal/stats"
)

func mustDay(t *testing.T, s string) stats.Day {
	t.Helper()
	d, err := stats.ParseDay(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestNiceCeil(t *testing.T) {
	cases := map[float64]float64{
		0:         1,
		3:         3,
		7:         8,
		9:         10,
		1.9e12:    2e12,
		2.1e12:    2.4e12,
		2.3e12:    2.4e12,
		48.6e12:   60e12,
		1234567.0: 1.6e6,
	}
	for in, want := range cases {
		if got := niceCeil(in); got != want {
			t.Errorf("niceCeil(%v) = %v, want %v", in, got, want)
		}
		if got := niceCeil(in); got < in {
			t.Errorf("niceCeil(%v) = %v is below the data", in, got)
		}
	}
}

func TestMapBucket(t *testing.T) {
	const largest = stats.Bytes(14e12)
	cases := []struct {
		v    stats.Bytes
		want int
	}{
		{0, 0},
		{largest, 5},
		{1, 1},
		{largest / 2, 5},
		{largest / 30, 3},
	}
	for _, c := range cases {
		if got := mapBucket(c.v, largest); got != c.want {
			t.Errorf("mapBucket(%d) = %d, want %d", c.v, got, c.want)
		}
	}
	if mapBucket(5, 0) != 0 {
		t.Error("no data must stay unshaded")
	}
}

func TestChartNeedsTwoBars(t *testing.T) {
	if newChart(nil, stats.Day{}) != nil || newChart([]stats.DailyBytes{{HTTP: 5}}, stats.Day{}) != nil {
		t.Error("a single day is not a chart")
	}
}

func TestChartStacksAndScales(t *testing.T) {
	c := newChart([]stats.DailyBytes{
		{Day: mustDay(t, "2026-12-13"), HTTP: 300, Rsync: 100},
		{Day: mustDay(t, "2026-12-14"), HTTP: 0, Rsync: 0},
	}, mustDay(t, "2026-12-14"))
	if c == nil || len(c.Bars) != 2 || len(c.Ticks) != chartTicks+1 {
		t.Fatalf("chart = %+v", c)
	}
	b := c.Bars[0]
	if b.HTTPH != "141.0" || b.RsyncH != "47.0" || b.RsyncY != coord(chartTop) {
		t.Errorf("bar = %+v", b)
	}
	if empty := c.Bars[1]; empty.HTTPH != "0.0" || empty.RsyncH != "0.0" {
		t.Errorf("empty day = %+v", empty)
	}
	if c.Bars[0].Partial || !c.Bars[1].Partial || !strings.Contains(c.Bars[1].Tip, "so far") {
		t.Errorf("only today is partial: %+v", c.Bars)
	}
	if c.Ticks[len(c.Ticks)-1].Label != "400 B" || c.Ticks[len(c.Ticks)-1].Y != coord(chartTop) {
		t.Errorf("top tick = %+v", c.Ticks[len(c.Ticks)-1])
	}
	if !strings.Contains(b.Tip, "400 B total") {
		t.Errorf("tip = %q", b.Tip)
	}
}

func TestLongRangesBucketByMonth(t *testing.T) {
	var daily []stats.DailyBytes
	for d := mustDay(t, "2026-01-01"); d.Before(mustDay(t, "2026-12-01")); d = d.Next() {
		daily = append(daily, stats.DailyBytes{Day: d, HTTP: 1})
	}
	bs := buckets(daily, mustDay(t, "2026-11-30"))
	if c := newChart(daily, mustDay(t, "2026-11-30")); c.Title != "Traffic per month" {
		t.Errorf("title = %q", c.Title)
	}
	if len(bs) != 11 || bs[0].label != "Jan 2026" || bs[0].http != 31 {
		t.Errorf("buckets = %d, first %+v", len(bs), bs[0])
	}
	if bs[0].partial || !bs[10].partial {
		t.Error("only the current month is partial")
	}
}

func TestFormatCount(t *testing.T) {
	for in, want := range map[uint64]string{0: "0", 999: "999", 1000: "1,000", 31240: "31,240", 1234567: "1,234,567"} {
		if got := formatCount(in); got != want {
			t.Errorf("formatCount(%d) = %q", in, got)
		}
	}
}

func TestCountryName(t *testing.T) {
	for code, want := range map[string]string{"SG": "Singapore", "MY": "Malaysia", "UNKNOWN": "UNKNOWN", "Other": "Other"} {
		if got := countryName(code); got != want {
			t.Errorf("countryName(%q) = %q, want %q", code, got, want)
		}
	}
}

func snapshot(t *testing.T) stats.Snapshot {
	t.Helper()
	d1, d2 := mustDay(t, "2026-12-13"), mustDay(t, "2026-12-14")
	a := stats.Aggregate{
		Traffic: []stats.TrafficRow{
			{Repo: "<script>alert(1)</script>", Country: "SG", Protocol: stats.HTTP, Bytes: 2e12, Requests: 1000},
			{Repo: "archlinux", Country: "MY", Protocol: stats.Rsync, Bytes: 1e12, Requests: 10},
			{Repo: "archlinux", Country: "US", Protocol: stats.HTTP, Bytes: 5e11, Requests: 10},
		},
		CountryMachines: []stats.CountryMachines{{Country: "SG", Machines: 500}, {Country: "MY", Machines: 300}, {Country: "US", Machines: 2}},
		Releases:        []stats.ReleaseRow{{Distro: "Fedora", Release: "43", Machines: 7}, {Distro: "Fedora", Release: "42", Machines: 3}},
		Daily:           []stats.DailyBytes{{Day: d1, HTTP: 1e12}, {Day: d2, HTTP: 15e11, Rsync: 1e12}},
		Machines:        []stats.DailyMachines{{Day: d1, Machines: 31000}, {Day: d2, Machines: 31480}},
	}
	fresh := []stats.Freshness{stats.NewFreshness("alpine", 10*time.Hour, 6*time.Hour), stats.NewFreshness("arch", time.Minute, time.Hour)}
	return stats.NewSnapshot(stats.Last30d, a, fresh, d1, time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC), stats.DefaultPolicy())
}

func TestRenderPage(t *testing.T) {
	world, err := geo.Load(strings.NewReader(`{"type":"FeatureCollection","features":[
		{"properties":{"ISO_A2":"SG"},"geometry":{"type":"Polygon","coordinates":[[[103,1],[104,1],[104,2],[103,1]]]}},
		{"properties":{"ISO_A2":"US"},"geometry":{"type":"Polygon","coordinates":[[[-100,30],[-90,30],[-90,40],[-100,30]]]}}]}`), 960)
	if err != nil {
		t.Fatal(err)
	}
	sg, _ := time.LoadLocation("Asia/Singapore")
	r, err := New("mirrors-apac", world, sg)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := r.Render(&buf, snapshot(t)); err != nil {
		t.Fatal(err)
	}
	html := buf.String()

	for _, want := range []string{
		"<title>mirrors-apac · 30 days</title>",
		`<a href="30d.html" aria-current="page">30d</a>`,
		`<a href="24h.html">24h</a>`,
		"3.5 TB",
		"31,240",
		`datetime="2026-12-14T02:00:00Z">14 Dec 2026 10:00 &#43;08`,
		"Singapore",
		"Malaysia",
		"busiest day 2.5 TB on 14 Dec 2026",
		"Last 30 days · updated",
		"1 / 2",
		"1 not in sync",
		"Fedora",
		"43 70%",
		`class="q5"`,
		"United States · not listed",
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"No IP addresses are published",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(html, "<script>alert(1)") {
		t.Error("repo name was not escaped")
	}
	if strings.Contains(html, "United States · 500") {
		t.Error("a country below the client threshold leaked onto the map")
	}
}

func TestRenderWithoutMapOrData(t *testing.T) {
	r, err := New("m", nil, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := r.Render(&buf, stats.NewSnapshot(stats.Last24h, stats.Aggregate{}, nil, stats.Day{}, time.Now(), stats.DefaultPolicy())); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, absent := range []string{`class="map"`, "Traffic per"} {
		if strings.Contains(html, absent) {
			t.Errorf("empty page still shows %q", absent)
		}
	}
	if !strings.Contains(html, "No traffic yet") {
		t.Error("empty state missing")
	}
}
