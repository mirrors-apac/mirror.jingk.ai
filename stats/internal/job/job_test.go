package job

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/ledger"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

type fakeLedger struct {
	closed     []stats.Day
	written    []stats.Day
	aggregated [][2]stats.Day
	writeErr   error
}

func (f *fakeLedger) ClosedDays(ctx context.Context, from, until stats.Day) ([]stats.Day, error) {
	return f.closed, nil
}

func (f *fakeLedger) WriteDay(ctx context.Context, day stats.Day, a stats.Aggregate, source ledger.Source) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	if source != ledger.FromMetrics {
		return fmt.Errorf("source %s", source)
	}
	f.written = append(f.written, day)
	return nil
}

func (f *fakeLedger) Aggregate(ctx context.Context, from, until stats.Day) (stats.Aggregate, error) {
	f.aggregated = append(f.aggregated, [2]stats.Day{from, until})
	return stats.Aggregate{Traffic: []stats.TrafficRow{{Repo: "archlinux", Country: "SG", Protocol: stats.HTTP, Bytes: 1000}}}, nil
}

type window struct {
	day      stats.Day
	from, to time.Time
}

type fakeMetrics struct {
	windows  []window
	failDay  stats.Day
	emptyDay stats.Day
}

func (f *fakeMetrics) Window(ctx context.Context, day stats.Day, from, to time.Time) (stats.Aggregate, error) {
	if day == f.failDay {
		return stats.Aggregate{}, errors.New("vm down")
	}
	f.windows = append(f.windows, window{day, from, to})
	if day == f.emptyDay {
		return stats.Aggregate{}, nil
	}
	return stats.Aggregate{Traffic: []stats.TrafficRow{{Repo: "alpine", Country: "MY", Protocol: stats.Rsync, Bytes: 10}}}, nil
}

func (f *fakeMetrics) Freshness(ctx context.Context, now time.Time) ([]stats.Freshness, error) {
	return []stats.Freshness{stats.NewFreshness("archlinux", time.Minute, false)}, nil
}

type fakeRenderer struct {
	snapshots []stats.Snapshot
}

func (f *fakeRenderer) Assets() map[string][]byte {
	return map[string][]byte{"globe.js": []byte("js")}
}

func (f *fakeRenderer) Render(w io.Writer, s stats.Snapshot) error {
	f.snapshots = append(f.snapshots, s)
	_, err := fmt.Fprintf(w, "%s %s", s.Range.Slug(), s.Totals.Bytes)
	return err
}

type fakePublisher struct {
	files map[string][]byte
}

func (f *fakePublisher) Publish(files map[string][]byte) error {
	f.files = files
	return nil
}

type fixture struct {
	ledger    *fakeLedger
	metrics   *fakeMetrics
	renderer  *fakeRenderer
	publisher *fakePublisher
	job       *Job
	loc       *time.Location
	now       time.Time
	today     stats.Day
}

func newFixture(t *testing.T, start string) *fixture {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	s, err := stats.ParseDay(start)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		ledger:    &fakeLedger{},
		metrics:   &fakeMetrics{},
		renderer:  &fakeRenderer{},
		publisher: &fakePublisher{},
		loc:       loc,
		now:       time.Date(2026, 12, 14, 9, 30, 0, 0, loc),
	}
	f.today = stats.DayOf(f.now, loc)
	cfg := Config{Start: s, RetentionDays: 90, Location: loc, Policy: stats.DefaultPolicy()}
	f.job = New(cfg, f.ledger, f.metrics, f.renderer, f.publisher)
	return f
}

func days(t *testing.T, ss ...string) []stats.Day {
	t.Helper()
	out := make([]stats.Day, 0, len(ss))
	for _, s := range ss {
		d, err := stats.ParseDay(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func TestRunClosesOnlyMissingPastDays(t *testing.T) {
	f := newFixture(t, "2026-12-10")
	f.ledger.closed = days(t, "2026-12-10", "2026-12-12")

	if err := f.job.Run(context.Background(), f.now); err != nil {
		t.Fatal(err)
	}
	if want := days(t, "2026-12-11", "2026-12-13"); !slices.Equal(f.ledger.written, want) {
		t.Errorf("closed %v, want %v", f.ledger.written, want)
	}
	first := f.metrics.windows[0]
	if !first.from.Equal(first.day.Start(f.loc)) || first.to.Sub(first.from) != 24*time.Hour {
		t.Errorf("closing window = %+v, want the whole local day", first)
	}
}

func TestADayWithNothingRecordedStaysOpen(t *testing.T) {
	f := newFixture(t, "2026-12-11")
	f.metrics.emptyDay = days(t, "2026-12-12")[0]
	if err := f.job.Run(context.Background(), f.now); err != nil {
		t.Fatal(err)
	}
	if want := days(t, "2026-12-11", "2026-12-13"); !slices.Equal(f.ledger.written, want) {
		t.Errorf("closed %v, want %v", f.ledger.written, want)
	}
}

func TestADayClosesOnlyOnceItsLastSamplesHaveArrived(t *testing.T) {
	f := newFixture(t, "2026-12-13")
	midnight := f.today.Start(f.loc)
	for _, tc := range []struct {
		after  time.Duration
		closed int
	}{{time.Minute, 0}, {settleTime, 1}} {
		f.ledger.written = nil
		if err := f.job.Run(context.Background(), midnight.Add(tc.after)); err != nil {
			t.Fatal(err)
		}
		if len(f.ledger.written) != tc.closed {
			t.Errorf("%s after midnight: closed %v", tc.after, f.ledger.written)
		}
	}
}

func TestRunOnlyLooksBackAsFarAsRetention(t *testing.T) {
	f := newFixture(t, "2020-01-01")
	if err := f.job.Run(context.Background(), f.now); err != nil {
		t.Fatal(err)
	}
	if len(f.ledger.written) != 90 {
		t.Fatalf("closed %d days, want 90", len(f.ledger.written))
	}
	if got := f.ledger.written[0].String(); got != "2026-09-15" {
		t.Errorf("first closed day = %s", got)
	}
	if last := f.ledger.written[len(f.ledger.written)-1]; last != f.today.AddDays(-1) {
		t.Errorf("last closed day = %s, today must stay open", last)
	}
}

func TestRunPublishesEveryRange(t *testing.T) {
	f := newFixture(t, "2026-12-01")
	f.ledger.closed = days(t, "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06",
		"2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13")

	if err := f.job.Run(context.Background(), f.now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"24h.html", "30d.html", "1y.html", "all.html", "index.html", "globe.js"} {
		if _, ok := f.publisher.files[name]; !ok {
			t.Errorf("%s not published", name)
		}
	}
	if string(f.publisher.files["index.html"]) != string(f.publisher.files["30d.html"]) {
		t.Error("index.html is not the default range")
	}
	if got := string(f.publisher.files["30d.html"]); got != "30d 1.0 kB" {
		t.Errorf("30d page = %q, want ledger plus today", got)
	}
	if got := string(f.publisher.files["24h.html"]); got != "24h 10 B" {
		t.Errorf("24h page = %q, want metrics only", got)
	}

	if want := [][2]stats.Day{
		{days(t, "2026-12-01")[0], f.today},
		{days(t, "2026-12-01")[0], f.today},
		{days(t, "2026-12-01")[0], f.today},
	}; !slices.Equal(f.ledger.aggregated, want) {
		t.Errorf("ledger reads = %v", f.ledger.aggregated)
	}

	rolling := f.metrics.windows[len(f.metrics.windows)-1]
	if !rolling.to.Equal(f.now) || rolling.to.Sub(rolling.from) != 24*time.Hour {
		t.Errorf("24h window = %+v", rolling)
	}
	for _, s := range f.renderer.snapshots {
		if !s.GeneratedAt.Equal(f.now) || len(s.Freshness) != 1 {
			t.Errorf("%s snapshot = %+v", s.Range.Slug(), s)
		}
	}
}

func TestRunStopsBeforePublishingWhenClosingFails(t *testing.T) {
	f := newFixture(t, "2026-12-12")
	f.metrics.failDay = days(t, "2026-12-13")[0]

	err := f.job.Run(context.Background(), f.now)
	if err == nil || !strings.Contains(err.Error(), "2026-12-13") {
		t.Fatalf("err = %v", err)
	}
	if f.publisher.files != nil {
		t.Error("published despite failure; the old page must stay")
	}
	if want := days(t, "2026-12-12"); !slices.Equal(f.ledger.written, want) {
		t.Errorf("written = %v", f.ledger.written)
	}
}

func TestRunStopsWhenLedgerWriteFails(t *testing.T) {
	f := newFixture(t, "2026-12-13")
	f.ledger.writeErr = errors.New("disk full")
	if err := f.job.Run(context.Background(), f.now); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v", err)
	}
	if f.publisher.files != nil {
		t.Error("published despite failure")
	}
}
