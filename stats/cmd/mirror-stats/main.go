package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mirrors-apac/mirror-stats/internal/collect"
	"github.com/mirrors-apac/mirror-stats/internal/geo"
	"github.com/mirrors-apac/mirror-stats/internal/job"
	"github.com/mirrors-apac/mirror-stats/internal/ledger"
	"github.com/mirrors-apac/mirror-stats/internal/publish"
	"github.com/mirrors-apac/mirror-stats/internal/render"
	"github.com/mirrors-apac/mirror-stats/internal/sample"
	"github.com/mirrors-apac/mirror-stats/internal/stats"
	"github.com/mirrors-apac/mirror-stats/internal/vm"
)

type options struct {
	title          string
	out            string
	world          string
	timezone       string
	start          string
	retention      int
	vmURL          string
	databaseURL    string
	freshnessLimit time.Duration
	timeout        time.Duration
	originLat      float64
	originLon      float64
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: mirror-stats run|mockup [flags]")
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]

	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	var o options
	fs.StringVar(&o.title, "title", env("MIRROR_STATS_TITLE", "mirrors-apac"), "page title")
	fs.StringVar(&o.out, "out", env("MIRROR_STATS_OUT", "out"), "directory the pages are published into")
	fs.StringVar(&o.world, "world", env("MIRROR_STATS_WORLD", ""), "atlas JSON from worldgen; empty uses the embedded one")
	fs.StringVar(&o.timezone, "timezone", env("MIRROR_STATS_TIMEZONE", "Asia/Singapore"), "timezone days are counted in")
	fs.StringVar(&o.start, "start", env("MIRROR_STATS_START", ""), "first day of the ledger, YYYY-MM-DD")
	fs.IntVar(&o.retention, "retention-days", 90, "how far back missing days are filled from VictoriaMetrics")
	fs.StringVar(&o.vmURL, "vm-url", env("MIRROR_STATS_VM_URL", ""), "VictoriaMetrics base URL")
	fs.StringVar(&o.databaseURL, "database-url", env("DATABASE_URL", ""), "ledger Postgres DSN")
	fs.DurationVar(&o.freshnessLimit, "freshness-limit", 6*time.Hour, "lag after which a repo counts as behind")
	fs.DurationVar(&o.timeout, "timeout", 2*time.Minute, "deadline for one run")
	fs.Float64Var(&o.originLat, "origin-lat", 1.35, "latitude the mirror serves from, where globe arcs start")
	fs.Float64Var(&o.originLon, "origin-lon", 103.82, "longitude the mirror serves from")
	fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	var err error
	switch cmd {
	case "run":
		err = run(ctx, o)
	case "mockup":
		err = mockup(ctx, o)
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		slog.Error("mirror-stats failed", "command", cmd, "err", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func run(ctx context.Context, o options) error {
	if o.vmURL == "" || o.databaseURL == "" || o.start == "" {
		return errors.New("run needs -vm-url, -database-url and -start")
	}
	loc, start, err := calendar(o)
	if err != nil {
		return err
	}
	client, err := vm.NewClient(o.vmURL, nil)
	if err != nil {
		return err
	}
	store, err := ledger.Open(ctx, o.databaseURL)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	renderer, publisher, err := output(o, loc)
	if err != nil {
		return err
	}
	metrics := collect.NewCollector(client, collect.DefaultQueries(), loc, o.freshnessLimit)
	cfg := job.Config{Start: start, RetentionDays: o.retention, Location: loc, Policy: stats.DefaultPolicy()}
	return job.New(cfg, store, metrics, renderer, publisher).Run(ctx, time.Now())
}

func mockup(ctx context.Context, o options) error {
	loc, err := time.LoadLocation(o.timezone)
	if err != nil {
		return err
	}
	now := time.Now().In(loc)
	today := stats.DayOf(now, loc)
	start := today.AddDays(-540)
	if o.start != "" {
		if start, err = stats.ParseDay(o.start); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(o.out, 0o755); err != nil {
		return err
	}
	renderer, publisher, err := output(o, loc)
	if err != nil {
		return err
	}
	cfg := job.Config{Start: start, RetentionDays: o.retention, Location: loc, Policy: stats.DefaultPolicy()}
	return job.New(cfg, sample.Ledger{Today: today}, sample.Metrics{Location: loc}, renderer, publisher).Run(ctx, now)
}

func calendar(o options) (*time.Location, stats.Day, error) {
	loc, err := time.LoadLocation(o.timezone)
	if err != nil {
		return nil, stats.Day{}, err
	}
	start, err := stats.ParseDay(o.start)
	if err != nil {
		return nil, stats.Day{}, fmt.Errorf("start: %w", err)
	}
	return loc, start, nil
}

func output(o options, loc *time.Location) (*render.Renderer, publish.Dir, error) {
	world, err := loadWorld(o.world)
	if err != nil {
		return nil, publish.Dir{}, err
	}
	renderer, err := render.New(render.Options{Title: o.title, World: world, Location: loc, Origin: geo.Point{o.originLon, o.originLat}})
	if err != nil {
		return nil, publish.Dir{}, err
	}
	publisher, err := publish.NewDir(o.out)
	if err != nil {
		return nil, publish.Dir{}, err
	}
	return renderer, publisher, nil
}

func loadWorld(path string) (*geo.World, error) {
	const width = 960
	if path == "" {
		return geo.Default(width)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	atlas, err := geo.ReadAtlas(f)
	if err != nil {
		return nil, err
	}
	return geo.NewWorld(atlas, width), nil
}
