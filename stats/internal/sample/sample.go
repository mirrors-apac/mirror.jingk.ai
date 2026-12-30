package sample

import (
	"context"
	"math"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/ledger"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

const tb = 1e12

var countries = []struct {
	code     string
	weight   float64
	machines uint64
}{
	{"SG", 0.29, 4100}, {"MY", 0.17, 2600}, {"ID", 0.13, 3100}, {"AU", 0.11, 1500},
	{"JP", 0.08, 1100}, {"IN", 0.07, 2300}, {"VN", 0.045, 900}, {"TH", 0.035, 700},
	{"PH", 0.025, 650}, {"HK", 0.02, 380}, {"TW", 0.015, 260}, {"NZ", 0.01, 150},
	{"KR", 0.008, 90}, {"US", 0.006, 12}, {"DE", 0.004, 9},
}

var repos = []struct {
	name   string
	weight float64
	rsync  float64
}{
	{"archlinux", 0.24, 0.22}, {"almalinux", 0.19, 0.18}, {"ubuntu", 0.16, 0.12},
	{"fedora", 0.13, 0.15}, {"debian", 0.10, 0.20}, {"linuxmint-iso", 0.07, 0.05},
	{"alpine", 0.05, 0.25}, {"endeavouros", 0.03, 0.10}, {"mxlinux", 0.02, 0.10},
	{"zorinos", 0.01, 0.05},
}

var releases = []stats.ReleaseRow{
	{Distro: "Ubuntu", Release: "24.04", Machines: 6100}, {Distro: "Ubuntu", Release: "26.04", Machines: 2200},
	{Distro: "Ubuntu", Release: "22.04", Machines: 1700}, {Distro: "Ubuntu", Release: "20.04", Machines: 300},
	{Distro: "AlmaLinux", Release: "9", Machines: 4200}, {Distro: "AlmaLinux", Release: "10", Machines: 3300},
	{Distro: "AlmaLinux", Release: "8", Machines: 600},
	{Distro: "Fedora", Release: "43", Machines: 3400}, {Distro: "Fedora", Release: "42", Machines: 2000},
	{Distro: "Fedora", Release: "41", Machines: 450},
	{Distro: "Debian", Release: "13", Machines: 2600}, {Distro: "Debian", Release: "12", Machines: 1900},
	{Distro: "Alpine", Release: "3.23", Machines: 1200}, {Distro: "Alpine", Release: "3.22", Machines: 700},
	{Distro: "Alpine", Release: "3.21", Machines: 200},
}

func Day(day stats.Day) stats.Aggregate {
	n := float64(day.Date().Unix() / 86400)
	scale := 1.6 + 0.35*math.Sin(n/2.3) + 0.15*math.Cos(n/11)
	if wd := day.Date().Weekday(); wd == time.Saturday || wd == time.Sunday {
		scale *= 0.8
	}
	return scaled(day, scale*tb, 1)
}

func Partial(day stats.Day, fraction float64) stats.Aggregate {
	return scaled(day, float64(Day(day).TotalBytes())*fraction, fraction)
}

func scaled(day stats.Day, total float64, fraction float64) stats.Aggregate {
	var a stats.Aggregate
	var machines uint64
	for _, c := range countries {
		for _, r := range repos {
			share := total * c.weight * r.weight
			a.Traffic = append(a.Traffic,
				stats.TrafficRow{Repo: r.name, Country: c.code, Protocol: stats.HTTP, Bytes: stats.Bytes(share * (1 - r.rsync)), Requests: uint64(share * (1 - r.rsync) / 4e6)},
				stats.TrafficRow{Repo: r.name, Country: c.code, Protocol: stats.Rsync, Bytes: stats.Bytes(share * r.rsync), Requests: uint64(share * r.rsync / 5e8)},
			)
		}
		m := uint64(float64(c.machines) * math.Max(fraction, 0.4))
		machines += m
		a.CountryMachines = append(a.CountryMachines, stats.CountryMachines{Country: c.code, Machines: m})
	}
	for _, r := range releases {
		a.Releases = append(a.Releases, stats.ReleaseRow{Distro: r.Distro, Release: r.Release, Machines: uint64(float64(r.Machines) * math.Max(fraction, 0.4))})
	}
	a.Machines = []stats.DailyMachines{{Day: day, Machines: machines}}
	return a.DailyFromTraffic(day)
}

func Freshness() []stats.Freshness {
	return []stats.Freshness{
		stats.NewFreshness("archlinux", 4*time.Minute, false).Covering(stats.FullCoverage()).ListedAt("https://archlinux.org/mirrors/"),
		stats.NewFreshness("almalinux", 11*time.Minute, false).Covering(stats.FullCoverage()),
		stats.NewFreshness("ubuntu", 23*time.Minute, false).Covering(stats.PartialCoverage([]string{"amd64", "arm64"})),
		stats.NewFreshness("fedora", 38*time.Minute, false).Covering(stats.FullCoverage()),
		stats.NewFreshness("debian", 65*time.Minute, false).Covering(stats.PartialCoverage([]string{"amd64", "arm64", "source"})),
		stats.NewFreshness("alpine", 9*time.Hour+40*time.Minute, true).Covering(stats.PartialCoverage([]string{"x86_64", "aarch64", "v3.22+"})),
		stats.UnknownFreshness("zorinos"),
	}
}

type Ledger struct {
	Today stats.Day
}

func (l Ledger) ClosedDays(ctx context.Context, from, until stats.Day) ([]stats.Day, error) {
	var days []stats.Day
	for d := from; d.Before(until); d = d.Next() {
		days = append(days, d)
	}
	return days, nil
}

func (l Ledger) WriteDay(ctx context.Context, day stats.Day, a stats.Aggregate, source ledger.Source) error {
	return nil
}

func (l Ledger) Aggregate(ctx context.Context, from, until stats.Day) (stats.Aggregate, error) {
	var a stats.Aggregate
	for d := from; d.Before(until); d = d.Next() {
		a = a.Merge(Day(d))
	}
	return a, nil
}

type Metrics struct {
	Location *time.Location
}

func (m Metrics) Window(ctx context.Context, day stats.Day, from, to time.Time) (stats.Aggregate, error) {
	return Partial(day, to.Sub(from).Hours()/24), nil
}

func (m Metrics) Freshness(ctx context.Context, now time.Time) ([]stats.Freshness, error) {
	return Freshness(), nil
}
