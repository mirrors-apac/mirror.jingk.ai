package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

func mustDay(t *testing.T, s string) stats.Day {
	t.Helper()
	d, err := stats.ParseDay(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestChartNeedsTwoBars(t *testing.T) {
	if newChart(nil, stats.Day{}) != nil || newChart([]stats.DailyBytes{{HTTP: 5}}, stats.Day{}) != nil {
		t.Error("a single day is not a chart")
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
	for in, want := range map[uint64]string{0: "0", 999: "999", 1000: "1,000", 31240: "31,240", 1234567: "1,234,567", 173537331: "173.5M", 2.5e9: "2.5B"} {
		if got := formatCount(in); got != want {
			t.Errorf("formatCount(%d) = %q", in, got)
		}
	}
}

func TestCountryName(t *testing.T) {
	for code, want := range map[string]string{"SG": "Singapore", "MY": "Malaysia", "UNKNOWN": "Unknown", "Other": "Other"} {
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
	fresh := []stats.Freshness{stats.NewFreshness("alpine", 10*time.Hour, true), stats.NewFreshness("arch", time.Minute, false)}
	return stats.NewSnapshot(stats.Last30d, a, fresh, d1, time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC), stats.DefaultPolicy())
}

func TestChartStacksAndScales(t *testing.T) {
	c := newChart([]stats.DailyBytes{
		{Day: mustDay(t, "2026-12-13"), HTTP: 300, Rsync: 100},
		{Day: mustDay(t, "2026-12-14"), HTTP: 0, Rsync: 0},
	}, mustDay(t, "2026-12-14"))
	if c == nil || len(c.Bars) != 2 || c.Title != "Traffic per day" {
		t.Fatalf("chart = %+v", c)
	}
	if b := c.Bars[0]; b.HTTP != 75 || b.Rsync != 25 || b.Label != "13 Dec" || !strings.Contains(b.Tip, "400 B total") {
		t.Errorf("bar = %+v", b)
	}
	if empty := c.Bars[1]; empty.HTTP != 0 || empty.Rsync != 0 {
		t.Errorf("empty day = %+v", empty)
	}
	if c.Bars[0].Partial || !c.Bars[1].Partial || !strings.Contains(c.Bars[1].Tip, "so far") {
		t.Errorf("only today is partial: %+v", c.Bars)
	}
	quiet := newChart([]stats.DailyBytes{{}, {}}, stats.Day{})
	if quiet.Bars[0].HTTP != 0 {
		t.Errorf("no traffic must not divide by zero: %+v", quiet.Bars)
	}
}

const twoCountries = `{"regions":[
	{"code":"SG","name":"Singapore","label":[103.8,1.35],"polygons":[[[[103,1],[104,1],[104,2],[103,1]]]]},
	{"code":"US","name":"United States","label":[-98,39],"polygons":[[[[-100,30],[-90,30],[-90,40],[-100,30]]]]}]}`

func world(t *testing.T, atlas string) *geo.World {
	t.Helper()
	a, err := geo.ReadAtlas(strings.NewReader(atlas))
	if err != nil {
		t.Fatal(err)
	}
	return geo.NewWorld(a)
}

func files(t *testing.T, o Options, s ...stats.Snapshot) map[string][]byte {
	t.Helper()
	r, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.Files(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestDataHoldsEveryPanel(t *testing.T) {
	sg, _ := time.LoadLocation("Asia/Singapore")
	f := files(t, Options{Title: "m", World: world(t, twoCountries), Location: sg, Origin: geo.Point{103.82, 1.35}}, snapshot(t))
	var all map[string]view
	if err := json.Unmarshal(f["data.json"], &all); err != nil {
		t.Fatal(err)
	}
	v, ok := all["30d"]
	if !ok || v.Period != "Last 30 days" || v.Updated != "14 Dec 2026 10:00 +08" {
		t.Fatalf("view = %+v", v)
	}
	want := []figure{
		{"Traffic served", "3.5 TB", "including 1.0 TB rsync"},
		{"Active machines", "31,240", "per day, average"},
		{"Requests", "1,020", "busiest 2.5 TB, 14 Dec"},
		{"Repos in sync", "1 / 2", "1 not in sync"},
	}
	for i, f := range v.Figures {
		if f != want[i] {
			t.Errorf("figure %d = %+v, want %+v", i, f, want[i])
		}
	}
	if c := v.Countries[0]; c != (rankRow{Code: "SG", Name: "Singapore", Bytes: "2.0 TB", Percent: "57.1%", Width: 100}) {
		t.Errorf("first country = %+v", c)
	}
	if len(v.Countries) != 3 || v.Countries[2].Name != "United States" {
		t.Errorf("a country with few machines is missing: %+v", v.Countries)
	}
	if d := v.Releases[0]; d.Distro != "Fedora" || d.Parts[0] != (releaseShare{Release: "43", Percent: "70%", Width: 70}) {
		t.Errorf("releases = %+v", v.Releases)
	}
	late := 0
	for _, s := range v.Sync {
		if s.Late {
			late++
		}
	}
	if len(v.Sync) != 2 || late != 1 {
		t.Errorf("sync = %+v", v.Sync)
	}
	if v.Globe.Origin != [2]float64{1.35, 103.82} || len(v.Globe.Points) != 2 || v.Globe.Points[0] != (globePoint{Code: "SG", Lat: 1.35, Lon: 103.8, Size: 1}) {
		t.Errorf("globe = %+v, want only countries on the map", v.Globe)
	}
}

func TestPagesDifferOnlyInTheirRange(t *testing.T) {
	since := time.Date(2021, 8, 1, 0, 0, 0, 0, time.UTC)
	month, day := snapshot(t), snapshot(t)
	day.Range = stats.Last24h
	f := files(t, Options{Title: "<mirror>", Location: time.UTC, Since: &since}, day, month)
	if !bytes.Equal(f["index.html"], f["30d.html"]) {
		t.Error("index.html is not the default range")
	}
	if got := strings.Replace(string(f["24h.html"]), `<body data-range="24h">`, `<body data-range="30d">`, 1); got != string(f["30d.html"]) {
		t.Error("the pages differ in more than their range")
	}
	for _, want := range []string{
		"<title>&lt;mirror&gt; statistics</title>",
		`data-since="2021-08">Serving packages since <span>August 2021</span>`,
		`<button data-range="24h" aria-pressed="false">24h</button><button data-range="30d"`,
		`href="https://github.com/mirrors-apac"`,
		`<script type="module" src="page.js"></script>`,
		"IP geolocation by DB-IP",
		"OpenStreetMap contributors",
	} {
		if !strings.Contains(string(f["index.html"]), want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(string(files(t, Options{Title: "m", Location: time.UTC}, month)["index.html"]), "Serving packages") {
		t.Error("the line must go when no month is set")
	}
}

func TestNoTrafficStillMakesAPage(t *testing.T) {
	f := files(t, Options{Title: "m", Location: time.UTC}, stats.NewSnapshot(stats.Last24h, stats.Aggregate{}, nil, stats.Day{}, time.Now(), stats.DefaultPolicy()))
	got := string(f["data.json"])
	for _, want := range []string{`"countries":[]`, `"repos":[]`, `"releases":[]`, `"sync":[]`, `"daily":null`, `"globe":null`} {
		if !strings.Contains(got, want) {
			t.Errorf("empty data is missing %s: %s", want, got)
		}
	}
}

func TestAssetsShipWithThePages(t *testing.T) {
	r, err := New(Options{Title: "m", Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := r.Files(nil)
	for _, name := range []string{"page.js", "page.css", "globe.js", "singapore.json", "logos.json", "three.module.js", "three.core.js", "earth-night.jpg", "earth-topology.png"} {
		if len(f[name]) == 0 {
			t.Errorf("%s missing", name)
		}
	}
	for file, needs := range map[string]string{"page.js": `from "./globe.js"`, "globe.js": `from "./three.module.js"`, "three.module.js": `from"./three.core.js"`} {
		if !bytes.Contains(f[file], []byte(needs)) {
			t.Errorf("%s no longer has %s", file, needs)
		}
	}
	f["globe.js"][0] = 'X'
	if again, _ := r.Files(nil); again["globe.js"][0] == 'X' {
		t.Error("Files leaked the embedded bytes")
	}
}

func TestGlobeSkipsFoldedCountries(t *testing.T) {
	ranking := stats.NewRanking([]stats.Entry{
		{Label: "SG", Bytes: 400, Clients: 100},
		{Label: "ZZ", Bytes: 200, Clients: 100},
		{Label: "US", Bytes: 100, Clients: 1},
	}, stats.Fold{Top: 2})
	g := newGlobe(world(t, twoCountries), ranking, geo.Point{103.82, 1.35})
	if len(g.Points) != 1 || g.Points[0].Code != "SG" {
		t.Errorf("globe = %+v", g)
	}
}

func TestBordersAsset(t *testing.T) {
	w := world(t, `{"regions":[
		{"code":"SG","name":"Singapore","label":[103.8,1.35],"polygons":[[[[103.61,1.21],[103.64,1.22],[104.03,1.24],[104.03,1.46],[103.61,1.21]]]]},
		{"code":"XX","name":"Speck","label":[0,0],"polygons":[[[[0.01,0.01],[0.02,0.02],[0.01,0.01]]]]}]}`)
	if got := string(files(t, Options{Title: "m", World: w, Location: time.UTC})["borders.json"]); got != `{"SG":[[103.6,1.2,104,1.2,104,1.5,103.6,1.2]]}` {
		t.Errorf("borders = %s", got)
	}
	if _, ok := files(t, Options{Title: "m", Location: time.UTC})["borders.json"]; ok {
		t.Error("no world, no borders")
	}
}
