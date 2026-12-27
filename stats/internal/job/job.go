package job

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/ledger"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

type Ledger interface {
	ClosedDays(ctx context.Context, from, until stats.Day) ([]stats.Day, error)
	WriteDay(ctx context.Context, day stats.Day, a stats.Aggregate, source ledger.Source) error
	Aggregate(ctx context.Context, from, until stats.Day) (stats.Aggregate, error)
}

type Metrics interface {
	Window(ctx context.Context, day stats.Day, from, to time.Time) (stats.Aggregate, error)
	Freshness(ctx context.Context, now time.Time) ([]stats.Freshness, error)
}

type Renderer interface {
	Render(w io.Writer, s stats.Snapshot) error
	Assets() map[string][]byte
}

type Publisher interface {
	Publish(files map[string][]byte) error
}

const settleTime = 15 * time.Minute

type Config struct {
	Start         stats.Day
	RetentionDays int
	Location      *time.Location
	Policy        stats.Policy
}

type Job struct {
	cfg       Config
	ledger    Ledger
	metrics   Metrics
	renderer  Renderer
	publisher Publisher
}

func New(cfg Config, l Ledger, m Metrics, r Renderer, p Publisher) *Job {
	return &Job{cfg: cfg, ledger: l, metrics: m, renderer: r, publisher: p}
}

func PageName(r stats.Range) string {
	return r.Slug() + ".html"
}

func (j *Job) Run(ctx context.Context, now time.Time) error {
	today := stats.DayOf(now, j.cfg.Location)

	if err := j.closeDays(ctx, today, now); err != nil {
		return err
	}

	live, err := j.metrics.Window(ctx, today, today.Start(j.cfg.Location), now)
	if err != nil {
		return fmt.Errorf("today so far: %w", err)
	}
	fresh, err := j.metrics.Freshness(ctx, now)
	if err != nil {
		return err
	}

	files := j.renderer.Assets()
	for _, r := range stats.Ranges() {
		agg, err := j.aggregate(ctx, r, today, now, live)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Slug(), err)
		}
		snap := stats.NewSnapshot(r, agg, fresh, j.cfg.Start, now, j.cfg.Policy)
		var buf bytes.Buffer
		if err := j.renderer.Render(&buf, snap); err != nil {
			return fmt.Errorf("render %s: %w", r.Slug(), err)
		}
		files[PageName(r)] = buf.Bytes()
	}
	files["index.html"] = files[PageName(stats.DefaultRange())]

	if err := j.publisher.Publish(files); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	return nil
}

func (j *Job) closeDays(ctx context.Context, today stats.Day, now time.Time) error {
	from := stats.Later(j.cfg.Start, today.AddDays(-j.cfg.RetentionDays))
	closed, err := j.ledger.ClosedDays(ctx, from, today)
	if err != nil {
		return fmt.Errorf("read closed days: %w", err)
	}
	for _, day := range stats.MissingDays(closed, from, today) {
		if now.Before(day.End(j.cfg.Location).Add(settleTime)) {
			continue
		}
		agg, err := j.metrics.Window(ctx, day, day.Start(j.cfg.Location), day.End(j.cfg.Location))
		if err != nil {
			return fmt.Errorf("collect %s: %w", day, err)
		}
		if len(agg.Traffic) == 0 {
			slog.Warn("no traffic recorded, leaving the day open", "day", day.String())
			continue
		}
		if err := j.ledger.WriteDay(ctx, day, agg, ledger.FromMetrics); err != nil {
			return fmt.Errorf("close %s: %w", day, err)
		}
	}
	return nil
}

func (j *Job) aggregate(ctx context.Context, r stats.Range, today stats.Day, now time.Time, live stats.Aggregate) (stats.Aggregate, error) {
	if r.Rolling() {
		from, to := r.Window(now)
		return j.metrics.Window(ctx, today, from, to)
	}
	past, err := j.ledger.Aggregate(ctx, r.FirstDay(today, j.cfg.Start), today)
	if err != nil {
		return stats.Aggregate{}, err
	}
	return past.Merge(live), nil
}
