package render

import (
	"bytes"
	"math"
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

func TestBubbleRadius(t *testing.T) {
	if r := bubbleRadius(100, 100, 500); r != 20 {
		t.Errorf("largest = %v", r)
	}
	if r := bubbleRadius(25, 100, 500); r != 10 {
		t.Errorf("a quarter of the traffic must be half the radius, got %v", r)
	}
	if r := bubbleRadius(1, 1e12, 500); r != 3 {
		t.Errorf("tiny countries keep a visible minimum, got %v", r)
	}
	if bubbleRadius(5, 0, 500) != 0 {
		t.Error("no data, no bubble")
	}
}

func TestFitBoxFramesTheData(t *testing.T) {
	full := box{w: 960, h: 467}
	b := fitBox([2]float64{680, 100}, [2]float64{830, 320}, full)
	if math.Abs(b.w/b.h-mapAspect) > 1e-9 {
		t.Errorf("aspect = %v", b.w/b.h)
	}
	if b.x > 680 || b.x+b.w < 830 || b.y > 100 || b.y+b.h < 320 {
		t.Errorf("box %+v does not contain the data", b)
	}
	if cx := b.x + b.w/2; math.Abs(cx-755) > 1e-6 {
		t.Errorf("box is not centred on the data: %v", cx)
	}

	single := fitBox([2]float64{750, 230}, [2]float64{750, 230}, full)
	if single.w < full.w*0.2-1e-9 {
		t.Errorf("one country must not zoom in all the way: %+v", single)
	}

	spread := fitBox([2]float64{0, 0}, [2]float64{960, 467}, full)
	if spread != aspectBox(full, mapAspect) {
		t.Errorf("data everywhere must show the whole world: %+v", spread)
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

func TestRenderPage(t *testing.T) {
	atlas, err := geo.ReadAtlas(strings.NewReader(`{"regions":[
		{"code":"SG","name":"Singapore","label":[103.8,1.35],"polygons":[[[[103,1],[104,1],[104,2],[103,1]]]]},
		{"code":"US","name":"United States","label":[-98,39],"polygons":[[[[-100,30],[-90,30],[-90,40],[-100,30]]]]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	world := geo.NewWorld(atlas, 960)
	sg, _ := time.LoadLocation("Asia/Singapore")
	r, err := New(Options{Title: "mirrors-apac", World: world, Location: sg, Origin: geo.Point{103.82, 1.35}})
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
		`data-code="SG" data-tip="Singapore · 2.0 TB · 57.1%"`,
		`<tr data-code="SG">`,
		`class="listed"`,
		`<script type="module" src="globe.js"></script>`,
		`"origin":[1.35,103.82]`,
		`{"code":"SG","name":"Singapore","lat":1.35,"lon":103.8,"share":0.5714,"size":1,"tip":"Singapore · 2.0 TB · 57.1%"}`,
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
	if !strings.Contains(html, `data-code="US"`) || !strings.Contains(html, "United States") {
		t.Error("a country with few machines is missing")
	}
}

func TestRenderWithoutMapOrData(t *testing.T) {
	r, err := New(Options{Title: "m", Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := r.Render(&buf, stats.NewSnapshot(stats.Last24h, stats.Aggregate{}, nil, stats.Day{}, time.Now(), stats.DefaultPolicy())); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, absent := range []string{`class="map"`, "Traffic per", "globe.js", `id="globe"`} {
		if strings.Contains(html, absent) {
			t.Errorf("empty page still shows %q", absent)
		}
	}
	if !strings.Contains(html, "No traffic yet") {
		t.Error("empty state missing")
	}
}

func TestAssetsShipWithThePages(t *testing.T) {
	r, err := New(Options{Title: "m", Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	a := r.Assets()
	for _, name := range []string{"globe.js", "three.module.js", "three.core.js", "earth-night.jpg", "earth-topology.png"} {
		if len(a[name]) == 0 {
			t.Errorf("%s missing", name)
		}
	}
	if !bytes.Contains(a["globe.js"], []byte(`from "./three.module.js"`)) || !bytes.Contains(a["three.module.js"], []byte(`from"./three.core.js"`)) {
		t.Error("asset import paths no longer line up")
	}
	a["globe.js"][0] = 'X'
	if r.Assets()["globe.js"][0] == 'X' {
		t.Error("Assets leaked the embedded bytes")
	}
}

func TestGlobeDataSkipsFoldedCountries(t *testing.T) {
	atlas, _ := geo.ReadAtlas(strings.NewReader(`{"regions":[
		{"code":"SG","name":"Singapore","label":[103.8,1.35],"polygons":[[[[103,1],[104,1],[104,2],[103,1]]]]},
		{"code":"US","name":"United States","label":[-98,39],"polygons":[[[[-100,30],[-90,30],[-90,40],[-100,30]]]]}]}`))
	world := geo.NewWorld(atlas, 960)
	ranking := stats.NewRanking([]stats.Entry{
		{Label: "SG", Bytes: 400, Clients: 100},
		{Label: "ZZ", Bytes: 200, Clients: 100},
		{Label: "US", Bytes: 100, Clients: 1},
	}, stats.Fold{Top: 2})
	js := string(newGlobe(world, ranking, geo.Point{103.82, 1.35}))
	if !strings.Contains(js, `"code":"SG"`) || strings.Contains(js, `"US"`) || strings.Contains(js, `"ZZ"`) {
		t.Errorf("globe data = %s", js)
	}
	if newGlobe(nil, ranking, geo.Point{}) != "" {
		t.Error("no world, no globe")
	}
}

func TestBordersAsset(t *testing.T) {
	atlas, err := geo.ReadAtlas(strings.NewReader(`{"regions":[
		{"code":"SG","name":"Singapore","label":[103.8,1.35],"polygons":[[[[103.61,1.21],[103.64,1.22],[104.03,1.24],[104.03,1.46],[103.61,1.21]]]]},
		{"code":"XX","name":"Speck","label":[0,0],"polygons":[[[[0.01,0.01],[0.02,0.02],[0.01,0.01]]]]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(Options{Title: "m", World: geo.NewWorld(atlas, 960), Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	got := string(r.Assets()["borders.json"])
	if got != `{"SG":[[103.6,1.2,104,1.2,104,1.5,103.6,1.2]]}` {
		t.Errorf("borders = %s", got)
	}
	if _, ok := mustRenderer(t).Assets()["borders.json"]; ok {
		t.Error("no world, no borders")
	}
}

func mustRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := New(Options{Title: "m", Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
