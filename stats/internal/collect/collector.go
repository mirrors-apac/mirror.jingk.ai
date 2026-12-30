package collect

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/vm"
)

const (
	windowPlaceholder = "$window"
	daysPlaceholder   = "$days"
	unknownLabel      = "unknown"
)

type Querier interface {
	Query(ctx context.Context, query string, at time.Time) ([]vm.Sample, error)
}

type Queries struct {
	Bytes           string
	Requests        string
	Machines        string
	CountryMachines string
	Releases        string
	SinceSync       string
	Late            string
	About           string
}

func DefaultQueries() Queries {
	return Queries{
		Bytes:           `sum by (repo, country, protocol) (increase_pure(mirror_bytes_total[$window]))`,
		Requests:        `sum by (repo, country, protocol) (increase_pure(mirror_requests_total[$window]))`,
		Machines:        `max(max_over_time(mirror_machines_daily{day=~"$days"}[$window]))`,
		CountryMachines: `max by (country) (max_over_time(mirror_country_machines_daily{day=~"$days"}[$window]))`,
		Releases:        `max by (distro, release) (max_over_time(mirror_release_machines_daily{day=~"$days"}[$window]))`,
		SinceSync:       `time() - max by (mirror) (mirror_last_success_timestamp_seconds)`,
		Late:            `max by (mirror) (mirror_stale)`,
		About:           `max by (mirror, coverage, keeps, listed) (mirror_info)`,
	}
}

type Collector struct {
	querier Querier
	queries Queries
	loc     *time.Location
}

func NewCollector(q Querier, queries Queries, loc *time.Location) *Collector {
	return &Collector{querier: q, queries: queries, loc: loc}
}

func (c *Collector) Window(ctx context.Context, day stats.Day, from, to time.Time) (stats.Aggregate, error) {
	if !from.Before(to) {
		return stats.Aggregate{}, fmt.Errorf("empty window %s to %s", from, to)
	}
	window := strconv.FormatInt(int64(to.Sub(from)/time.Second), 10) + "s"
	expand := strings.NewReplacer(windowPlaceholder, window, daysPlaceholder, c.daysBetween(from, to)).Replace

	bytes, err := c.querier.Query(ctx, expand(c.queries.Bytes), to)
	if err != nil {
		return stats.Aggregate{}, fmt.Errorf("bytes: %w", err)
	}
	requests, err := c.querier.Query(ctx, expand(c.queries.Requests), to)
	if err != nil {
		return stats.Aggregate{}, fmt.Errorf("requests: %w", err)
	}
	machines, err := c.querier.Query(ctx, expand(c.queries.Machines), to)
	if err != nil {
		return stats.Aggregate{}, fmt.Errorf("machines: %w", err)
	}
	countries, err := c.querier.Query(ctx, expand(c.queries.CountryMachines), to)
	if err != nil {
		return stats.Aggregate{}, fmt.Errorf("country machines: %w", err)
	}
	releases, err := c.querier.Query(ctx, expand(c.queries.Releases), to)
	if err != nil {
		return stats.Aggregate{}, fmt.Errorf("releases: %w", err)
	}

	agg := stats.Aggregate{
		Traffic:         trafficRows(bytes, requests),
		CountryMachines: countryMachines(countries),
		Releases:        releaseRows(releases),
		Machines:        []stats.DailyMachines{{Day: day, Machines: sumCounts(machines)}},
	}
	return agg.DailyFromTraffic(day), nil
}

func (c *Collector) daysBetween(from, to time.Time) string {
	last := stats.DayOf(to.Add(-time.Nanosecond), c.loc)
	var days []string
	for d := stats.DayOf(from, c.loc); !last.Before(d); d = d.Next() {
		days = append(days, d.String())
	}
	return strings.Join(days, "|")
}

func (c *Collector) Day(ctx context.Context, day stats.Day) (stats.Aggregate, error) {
	return c.Window(ctx, day, day.Start(c.loc), day.End(c.loc))
}

func (c *Collector) Freshness(ctx context.Context, now time.Time) ([]stats.Freshness, error) {
	samples, err := c.querier.Query(ctx, c.queries.SinceSync, now)
	if err != nil {
		return nil, fmt.Errorf("time since sync: %w", err)
	}
	flags, err := c.querier.Query(ctx, c.queries.Late, now)
	if err != nil {
		return nil, fmt.Errorf("late mirrors: %w", err)
	}
	described, err := c.querier.Query(ctx, c.queries.About, now)
	if err != nil {
		return nil, fmt.Errorf("about mirrors: %w", err)
	}
	about := map[string]vm.Sample{}
	for _, s := range described {
		about[label(s, "mirror")] = s
	}
	late := map[string]bool{}
	for _, s := range flags {
		late[label(s, "mirror")] = s.Value > 0
	}
	out := make([]stats.Freshness, 0, len(samples))
	for _, s := range samples {
		lag := time.Duration(s.Value * float64(time.Second))
		name := label(s, "mirror")
		fresh := stats.NewFreshness(name, lag, late[name])
		out = append(out, fresh.Covering(coverage(about[name])).ListedAt(about[name].Labels["listed"]))
	}
	return out, nil
}

func coverage(s vm.Sample) stats.Coverage {
	switch s.Labels["coverage"] {
	case "full":
		return stats.FullCoverage()
	case "partial":
		return stats.PartialCoverage(strings.FieldsFunc(s.Labels["keeps"], func(r rune) bool { return r == ',' }))
	}
	return stats.Coverage{}
}

type trafficKey struct {
	repo, country string
	protocol      stats.Protocol
}

func trafficRows(bytes, requests []vm.Sample) []stats.TrafficRow {
	rows := map[trafficKey]stats.TrafficRow{}
	key := func(s vm.Sample) trafficKey {
		return trafficKey{
			repo:     label(s, "repo"),
			country:  strings.ToUpper(label(s, "country")),
			protocol: stats.Protocol(label(s, "protocol")),
		}
	}
	for _, s := range bytes {
		k := key(s)
		row := rows[k]
		row.Bytes += stats.Bytes(count(s))
		rows[k] = row
	}
	for _, s := range requests {
		k := key(s)
		row := rows[k]
		row.Requests += count(s)
		rows[k] = row
	}

	out := make([]stats.TrafficRow, 0, len(rows))
	for k, row := range rows {
		if row.Bytes == 0 && row.Requests == 0 {
			continue
		}
		row.Repo, row.Country, row.Protocol = k.repo, k.country, k.protocol
		out = append(out, row)
	}
	return out
}

func countryMachines(samples []vm.Sample) []stats.CountryMachines {
	out := make([]stats.CountryMachines, 0, len(samples))
	for _, s := range samples {
		out = append(out, stats.CountryMachines{Country: strings.ToUpper(label(s, "country")), Machines: count(s)})
	}
	return out
}

func releaseRows(samples []vm.Sample) []stats.ReleaseRow {
	out := make([]stats.ReleaseRow, 0, len(samples))
	for _, s := range samples {
		out = append(out, stats.ReleaseRow{Distro: label(s, "distro"), Release: label(s, "release"), Machines: count(s)})
	}
	return out
}

func sumCounts(samples []vm.Sample) uint64 {
	var total uint64
	for _, s := range samples {
		total += count(s)
	}
	return total
}

func count(s vm.Sample) uint64 {
	if s.Value <= 0 {
		return 0
	}
	return uint64(math.Round(s.Value))
}

func label(s vm.Sample, name string) string {
	if v := s.Labels[name]; v != "" {
		return v
	}
	return unknownLabel
}
