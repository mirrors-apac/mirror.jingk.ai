package render

import (
	"fmt"
	"math"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/mirrors-apac/mirror-stats/internal/geo"
	"github.com/mirrors-apac/mirror-stats/internal/stats"
)

const (
	chartWidth   = 720.0
	chartHeight  = 220.0
	chartLeft    = 56.0
	chartRight   = 8.0
	chartTop     = 8.0
	chartBottom  = 24.0
	chartTicks   = 4
	maxDailyBars = 92
	mapBuckets   = 5
)

type navItem struct {
	Label   string
	Href    string
	Current bool
}

type rankRow struct {
	Code    string
	Label   string
	Bytes   string
	Percent string
	Width   string
	Other   bool
}

type releaseSegment struct {
	Release string
	Percent string
	Width   string
	Slot    int
}

type distroRow struct {
	Distro   string
	Segments []releaseSegment
}

type freshnessRow struct {
	Repo   string
	Lag    string
	Status string
	Behind bool
	Known  bool
}

type bar struct {
	X, W           string
	HTTPY, HTTPH   string
	RsyncY, RsyncH string
	Tip            string
	Partial        bool
}

type tick struct {
	Y     string
	Label string
}

type xLabel struct {
	X     string
	Label string
}

type chart struct {
	Title         string
	Width, Height string
	Left, Right   string
	Baseline      string
	Bars          []bar
	Ticks         []tick
	Labels        []xLabel
}

type mapCountry struct {
	Code   string
	Path   string
	Bucket int
	Tip    string
}

type worldMap struct {
	ViewBox   string
	Countries []mapCountry
}

type view struct {
	Title      string
	RangeLabel string
	Period     string
	Updated    string
	UpdatedISO string
	Since      string
	Nav        []navItem
	Total      string
	HTTP       string
	Rsync      string
	Requests   string
	Machines   string
	Peak       string
	InSync     string
	SyncNote   string
	Chart      *chart
	Map        *worldMap
	Countries  []rankRow
	Repos      []rankRow
	Distros    []distroRow
	Freshness  []freshnessRow
}

func newView(title string, s stats.Snapshot, world *geo.World, loc *time.Location) view {
	v := view{
		Title:      title,
		RangeLabel: s.Range.Label(),
		Period:     period(s.Range),
		Updated:    s.GeneratedAt.In(loc).Format("2 Jan 2006 15:04 MST"),
		UpdatedISO: s.GeneratedAt.UTC().Format(time.RFC3339),
		Since:      s.Since.Date().Format("January 2006"),
		Total:      s.Totals.Bytes.String(),
		HTTP:       s.Totals.HTTP.String(),
		Rsync:      s.Totals.Rsync.String(),
		Requests:   formatCount(s.Totals.Requests),
		Machines:   formatCount(s.Machines),
		Countries:  rankRows(s.Countries, countryName),
		Repos:      rankRows(s.Repos, func(l string) string { return l }),
		Distros:    distroRows(s.Releases),
		Freshness:  freshnessRows(s.Freshness),
		Chart:      newChart(s.Daily, stats.DayOf(s.GeneratedAt, loc)),
		Map:        newWorldMap(world, s.Countries),
	}
	for _, r := range stats.Ranges() {
		v.Nav = append(v.Nav, navItem{Label: r.Slug(), Href: r.Slug() + ".html", Current: r == s.Range})
	}
	if peak := s.PeakDay(); peak.Total() > 0 {
		v.Peak = fmt.Sprintf("%s on %s", peak.Total(), peak.Day.Date().Format("2 Jan 2006"))
	}
	if n := len(s.Freshness); n > 0 {
		v.InSync = fmt.Sprintf("%d / %d", s.InSync(), n)
		if behind := n - s.InSync(); behind > 0 {
			v.SyncNote = fmt.Sprintf("%d not in sync", behind)
		} else {
			v.SyncNote = "all repos current"
		}
	}
	return v
}

func period(r stats.Range) string {
	if r == stats.AllTime {
		return r.Label()
	}
	return "Last " + r.Label()
}

func formatCount(n uint64) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func percent(f float64) string {
	switch {
	case f <= 0:
		return "0%"
	case f < 0.001:
		return "<0.1%"
	default:
		return fmt.Sprintf("%.1f%%", f*100)
	}
}

func coord(f float64) string {
	return fmt.Sprintf("%.1f", f)
}

func countryName(code string) string {
	if code == stats.OtherLabel {
		return code
	}
	region, err := language.ParseRegion(code)
	if err != nil {
		return code
	}
	if name := display.English.Regions().Name(region); name != "" {
		return name
	}
	return code
}

func rankRows(r stats.Ranking, name func(string) string) []rankRow {
	largest := r.Largest()
	entries := r.Entries()
	rows := make([]rankRow, 0, len(entries))
	for _, e := range entries {
		width := 0.0
		if largest > 0 {
			width = float64(e.Bytes) / float64(largest) * 100
		}
		rows = append(rows, rankRow{
			Code:    e.Label,
			Label:   name(e.Label),
			Bytes:   e.Bytes.String(),
			Percent: percent(e.Fraction),
			Width:   coord(width),
			Other:   e.Other(),
		})
	}
	return rows
}

func distroRows(in []stats.DistroReleases) []distroRow {
	rows := make([]distroRow, 0, len(in))
	for _, d := range in {
		row := distroRow{Distro: d.Distro}
		for i, r := range d.Releases {
			slot := min(i, 2)
			if r.Release == stats.OtherLabel {
				slot = 3
			}
			row.Segments = append(row.Segments, releaseSegment{
				Release: r.Release,
				Percent: fmt.Sprintf("%.0f%%", r.Fraction*100),
				Width:   coord(r.Fraction * 100),
				Slot:    slot,
			})
		}
		rows = append(rows, row)
	}
	return rows
}

func freshnessRows(in []stats.Freshness) []freshnessRow {
	rows := make([]freshnessRow, 0, len(in))
	for _, f := range in {
		rows = append(rows, freshnessRow{
			Repo:   f.Repo(),
			Lag:    f.Lag(),
			Status: f.Status().String(),
			Behind: f.Status() == stats.Behind,
			Known:  f.Status() != stats.Unknown,
		})
	}
	return rows
}

type bucket struct {
	label   string
	tip     string
	http    stats.Bytes
	rsync   stats.Bytes
	partial bool
}

func buckets(daily []stats.DailyBytes, today stats.Day) []bucket {
	if len(daily) <= maxDailyBars {
		out := make([]bucket, 0, len(daily))
		for _, d := range daily {
			b := bucket{label: d.Day.Date().Format("2 Jan"), tip: d.Day.Date().Format("Mon 2 Jan 2006"), http: d.HTTP, rsync: d.Rsync}
			if d.Day == today {
				b.partial = true
				b.tip += " (so far)"
			}
			out = append(out, b)
		}
		return out
	}
	month := today.Date().Format("Jan 2006")
	var out []bucket
	for _, d := range daily {
		label := d.Day.Date().Format("Jan 2006")
		if len(out) == 0 || out[len(out)-1].label != label {
			b := bucket{label: label, tip: label, partial: label == month}
			if b.partial {
				b.tip += " (so far)"
			}
			out = append(out, b)
		}
		out[len(out)-1].http += d.HTTP
		out[len(out)-1].rsync += d.Rsync
	}
	return out
}

func niceCeil(v float64) float64 {
	if v <= 0 {
		return 1
	}
	step := v / chartTicks
	mag := math.Pow(10, math.Floor(math.Log10(step)))
	for _, m := range []float64{1, 1.5, 2, 2.5, 3, 4, 5, 6, 7.5, 10} {
		if m*mag >= step {
			return m * mag * chartTicks
		}
	}
	return 10 * mag * chartTicks
}

func newChart(daily []stats.DailyBytes, today stats.Day) *chart {
	bs := buckets(daily, today)
	if len(bs) < 2 {
		return nil
	}
	var peak stats.Bytes
	for _, b := range bs {
		peak = max(peak, b.http+b.rsync)
	}
	top := niceCeil(float64(peak))
	plotW := chartWidth - chartLeft - chartRight
	plotH := chartHeight - chartTop - chartBottom
	slot := plotW / float64(len(bs))
	gap := math.Max(1, math.Min(4, slot*0.2))
	y := func(v float64) float64 { return chartTop + plotH - v/top*plotH }

	title := "Traffic per day"
	if len(daily) > maxDailyBars {
		title = "Traffic per month"
	}
	c := &chart{
		Title:    title,
		Width:    coord(chartWidth),
		Height:   coord(chartHeight),
		Left:     coord(chartLeft),
		Right:    coord(chartWidth - chartRight),
		Baseline: coord(y(0)),
	}
	for i := 0; i <= chartTicks; i++ {
		v := top * float64(i) / chartTicks
		c.Ticks = append(c.Ticks, tick{Y: coord(y(v)), Label: stats.Bytes(v).String()})
	}
	every := max(1, len(bs)/6)
	for i, b := range bs {
		x := chartLeft + float64(i)*slot + gap/2
		httpTop := y(float64(b.http))
		totalTop := y(float64(b.http + b.rsync))
		c.Bars = append(c.Bars, bar{
			X:       coord(x),
			W:       coord(slot - gap),
			HTTPY:   coord(httpTop),
			HTTPH:   coord(y(0) - httpTop),
			RsyncY:  coord(totalTop),
			RsyncH:  coord(httpTop - totalTop),
			Tip:     fmt.Sprintf("%s · %s total · HTTP %s · rsync %s", b.tip, b.http+b.rsync, b.http, b.rsync),
			Partial: b.partial,
		})
		if i%every == 0 {
			c.Labels = append(c.Labels, xLabel{X: coord(x + (slot-gap)/2), Label: b.label})
		}
	}
	return c
}

func newWorldMap(world *geo.World, countries stats.Ranking) *worldMap {
	if world == nil {
		return nil
	}
	shown := map[string]stats.Entry{}
	var largest stats.Bytes
	for _, e := range countries.Entries() {
		if e.Other() {
			continue
		}
		shown[e.Label] = e
		largest = max(largest, e.Bytes)
	}

	m := &worldMap{ViewBox: fmt.Sprintf("0 0 %s %s", coord(world.Width()), coord(world.Height()))}
	for _, c := range world.Countries() {
		mc := mapCountry{Code: c.Code, Path: c.Path, Tip: countryName(c.Code) + " · not listed"}
		if e, ok := shown[c.Code]; ok {
			mc.Bucket = mapBucket(e.Bytes, largest)
			mc.Tip = fmt.Sprintf("%s · %s · %s", countryName(c.Code), e.Bytes, percent(e.Fraction))
		}
		m.Countries = append(m.Countries, mc)
	}
	return m
}

func mapBucket(v, largest stats.Bytes) int {
	if v == 0 || largest == 0 {
		return 0
	}
	ratio := math.Log1p(float64(v)) / math.Log1p(float64(largest))
	floor := math.Log1p(float64(largest)/1000) / math.Log1p(float64(largest))
	scaled := (ratio - floor) / (1 - floor)
	return min(mapBuckets, max(1, int(math.Ceil(scaled*mapBuckets))))
}
