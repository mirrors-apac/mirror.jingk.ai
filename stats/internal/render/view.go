package render

import (
	"fmt"
	"math"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

const maxDailyBars = 92

type figure struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Note  string `json:"note"`
}

type rankRow struct {
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	Bytes   string  `json:"bytes"`
	Percent string  `json:"percent"`
	Width   float64 `json:"width"`
}

type releaseShare struct {
	Release string  `json:"release"`
	Percent string  `json:"percent"`
	Width   float64 `json:"width"`
	Other   bool    `json:"other,omitempty"`
}

type distroRow struct {
	Distro string         `json:"distro"`
	Parts  []releaseShare `json:"parts"`
}

type syncRow struct {
	Repo     string   `json:"repo"`
	Lag      string   `json:"lag"`
	Status   string   `json:"status"`
	Late     bool     `json:"late,omitempty"`
	Coverage string   `json:"coverage,omitempty"`
	Keeps    []string `json:"keeps,omitempty"`
	Listing  string   `json:"listing,omitempty"`
}

type bar struct {
	Label   string  `json:"label"`
	Tip     string  `json:"tip"`
	HTTP    float64 `json:"http"`
	Rsync   float64 `json:"rsync"`
	Partial bool    `json:"partial,omitempty"`
}

type chart struct {
	Title string `json:"title"`
	Bars  []bar  `json:"bars"`
}

type globePoint struct {
	Code string  `json:"code"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Size float64 `json:"size"`
}

type globe struct {
	Origin [2]float64   `json:"origin"`
	Points []globePoint `json:"points"`
}

type view struct {
	Period    string      `json:"period"`
	Updated   string      `json:"updated"`
	Figures   []figure    `json:"kpis"`
	Countries []rankRow   `json:"countries"`
	Repos     []rankRow   `json:"repos"`
	Releases  []distroRow `json:"releases"`
	Sync      []syncRow   `json:"sync"`
	Daily     *chart      `json:"daily"`
	Globe     *globe      `json:"globe"`
}

func newView(opts Options, s stats.Snapshot) view {
	return view{
		Period:    period(s.Range),
		Updated:   s.GeneratedAt.In(opts.Location).Format("2 Jan 2006 15:04 MST"),
		Figures:   figures(s),
		Countries: rankRows(s.Countries, countryName),
		Repos:     rankRows(s.Repos, func(l string) string { return l }),
		Releases:  distroRows(s.Releases),
		Sync:      syncRows(s.Freshness),
		Daily:     newChart(s.Daily, stats.DayOf(s.GeneratedAt, opts.Location)),
		Globe:     newGlobe(opts.World, s.Countries, opts.Origin),
	}
}

func figures(s stats.Snapshot) []figure {
	busiest := "HTTP and rsync"
	if peak := s.PeakDay(); peak.Total() > 0 {
		busiest = fmt.Sprintf("busiest %s, %s", peak.Total(), peak.Day.Date().Format("2 Jan"))
	}
	inSync, note := "–", "not known yet"
	if n := len(s.Freshness); n > 0 {
		inSync, note = fmt.Sprintf("%d / %d", s.InSync(), n), "all repos current"
		if behind := n - s.InSync(); behind > 0 {
			note = fmt.Sprintf("%d not in sync", behind)
		}
	}
	return []figure{
		{Label: "Traffic served", Value: s.Totals.Bytes.String(), Note: fmt.Sprintf("including %s rsync", s.Totals.Rsync)},
		{Label: "Active machines", Value: formatCount(s.Machines), Note: "per day, average"},
		{Label: "Requests", Value: formatCount(s.Totals.Requests), Note: busiest},
		{Label: "Repos in sync", Value: inSync, Note: note},
	}
}

func period(r stats.Range) string {
	if r == stats.AllTime {
		return r.Label()
	}
	return "Last " + r.Label()
}

func formatCount(n uint64) string {
	if n >= 1e9 {
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	}
	if n >= 1e7 {
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	}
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

func tenth(f float64) float64 {
	return math.Round(f*10) / 10
}

var shortNames = map[string]string{
	"HK": "Hong Kong",
	"MO": "Macau",
}

func countryName(code string) string {
	if code == stats.OtherLabel {
		return code
	}
	if code == "UNKNOWN" {
		return "Unknown"
	}
	if name, ok := shortNames[code]; ok {
		return name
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
		row := rankRow{Code: e.Label, Name: name(e.Label), Bytes: e.Bytes.String(), Percent: percent(e.Fraction)}
		if largest > 0 {
			row.Width = tenth(math.Min(1, float64(e.Bytes)/float64(largest)) * 100)
		}
		rows = append(rows, row)
	}
	return rows
}

func distroRows(in []stats.DistroReleases) []distroRow {
	rows := make([]distroRow, 0, len(in))
	for _, d := range in {
		row := distroRow{Distro: d.Distro}
		for _, r := range d.Releases {
			row.Parts = append(row.Parts, releaseShare{
				Release: r.Release,
				Percent: fmt.Sprintf("%.0f%%", r.Fraction*100),
				Width:   tenth(r.Fraction * 100),
				Other:   r.Release == stats.OtherLabel,
			})
		}
		rows = append(rows, row)
	}
	return rows
}

func syncRows(in []stats.Freshness) []syncRow {
	rows := make([]syncRow, 0, len(in))
	for _, f := range in {
		rows = append(rows, syncRow{Repo: f.Repo(), Lag: f.Lag(), Status: f.Status().String(), Late: f.Status() != stats.InSync, Coverage: f.Coverage().String(), Keeps: f.Coverage().Keeps(), Listing: f.Listing()})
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

func newChart(daily []stats.DailyBytes, today stats.Day) *chart {
	bs := buckets(daily, today)
	if len(bs) < 2 {
		return nil
	}
	var peak stats.Bytes
	for _, b := range bs {
		peak = max(peak, b.http+b.rsync)
	}
	share := func(v stats.Bytes) float64 {
		if peak == 0 {
			return 0
		}
		return tenth(float64(v) / float64(peak) * 100)
	}
	c := &chart{Title: "Traffic per day"}
	if len(daily) > maxDailyBars {
		c.Title = "Traffic per month"
	}
	for _, b := range bs {
		c.Bars = append(c.Bars, bar{
			Label:   b.label,
			Tip:     fmt.Sprintf("%s · %s total · HTTP %s · rsync %s", b.tip, b.http+b.rsync, b.http, b.rsync),
			HTTP:    share(b.http),
			Rsync:   share(b.rsync),
			Partial: b.partial,
		})
	}
	return c
}

func newGlobe(world *geo.World, countries stats.Ranking, origin geo.Point) *globe {
	if world == nil {
		return nil
	}
	where := map[string]geo.Country{}
	for _, c := range world.Countries() {
		where[c.Code] = c
	}
	var largest stats.Bytes
	entries := countries.Entries()
	for _, e := range entries {
		if !e.Other() {
			largest = max(largest, e.Bytes)
		}
	}
	g := &globe{Origin: [2]float64{origin[1], origin[0]}, Points: []globePoint{}}
	for _, e := range entries {
		c, ok := where[e.Label]
		if e.Other() || !ok || e.Bytes == 0 {
			continue
		}
		g.Points = append(g.Points, globePoint{
			Code: e.Label,
			Lat:  math.Round(c.Lat*100) / 100,
			Lon:  math.Round(c.Lon*100) / 100,
			Size: math.Round(math.Sqrt(float64(e.Bytes)/float64(largest))*1000) / 1000,
		})
	}
	return g
}
