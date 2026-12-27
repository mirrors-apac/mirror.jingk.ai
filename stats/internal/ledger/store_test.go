package ledger

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("MIRROR_STATS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MIRROR_STATS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `DROP TABLE IF EXISTS daily_releases, daily_country_machines, daily_machines, daily_traffic, days, schema_migrations`); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func parse(t *testing.T, s string) stats.Day {
	t.Helper()
	d, err := stats.ParseDay(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func dayAggregate(d stats.Day, bytes stats.Bytes) stats.Aggregate {
	return stats.Aggregate{
		Traffic: []stats.TrafficRow{
			{Repo: "archlinux", Country: "SG", Protocol: stats.HTTP, Bytes: bytes, Requests: 10},
			{Repo: "archlinux", Country: "SG", Protocol: stats.Rsync, Bytes: bytes / 2, Requests: 1},
		},
		CountryMachines: []stats.CountryMachines{{Country: "SG", Machines: 40}},
		Releases:        []stats.ReleaseRow{{Distro: "Fedora", Release: "43", Machines: 7}},
		Machines:        []stats.DailyMachines{{Day: d, Machines: 40}},
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s := testStore(t)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestWriteDayIsIdempotent(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	d := parse(t, "2026-12-13")

	if err := s.WriteDay(ctx, d, dayAggregate(d, 100), FromMetrics); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteDay(ctx, d, dayAggregate(d, 300), FromMetrics); err != nil {
		t.Fatal(err)
	}

	a, err := s.Aggregate(ctx, d, d.Next())
	if err != nil {
		t.Fatal(err)
	}
	if a.TotalBytes() != 450 {
		t.Errorf("total = %d, want the rewrite to replace the day", a.TotalBytes())
	}
	if want := []stats.DailyBytes{{Day: d, HTTP: 300, Rsync: 150}}; !slices.Equal(a.Daily, want) {
		t.Errorf("daily = %+v", a.Daily)
	}
}

func TestClosedDaysAndAggregateRespectBounds(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	for _, ds := range []string{"2026-12-10", "2026-12-11", "2026-12-12"} {
		d := parse(t, ds)
		if err := s.WriteDay(ctx, d, dayAggregate(d, 100), FromMetrics); err != nil {
			t.Fatal(err)
		}
	}

	closed, err := s.ClosedDays(ctx, parse(t, "2026-12-11"), parse(t, "2026-12-12"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []stats.Day{parse(t, "2026-12-11")}; !slices.Equal(closed, want) {
		t.Errorf("closed = %v", closed)
	}

	a, err := s.Aggregate(ctx, parse(t, "2026-12-10"), parse(t, "2026-12-12"))
	if err != nil {
		t.Fatal(err)
	}
	if a.TotalBytes() != 300 || len(a.Daily) != 2 || len(a.Machines) != 2 {
		t.Errorf("aggregate = %+v", a)
	}
	if len(a.CountryMachines) != 1 || a.CountryMachines[0].Machines != 80 {
		t.Errorf("country machines = %+v", a.CountryMachines)
	}
	if len(a.Releases) != 1 || a.Releases[0].Machines != 14 {
		t.Errorf("releases = %+v", a.Releases)
	}
}

func TestWriteDayRollsBackOnBadRow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	d := parse(t, "2026-12-13")
	bad := dayAggregate(d, 100)
	bad.Traffic = append(bad.Traffic, bad.Traffic[0])
	if err := s.WriteDay(ctx, d, bad, FromMetrics); err == nil {
		t.Fatal("duplicate primary key accepted")
	}
	closed, err := s.ClosedDays(ctx, d, d.Next())
	if err != nil {
		t.Fatal(err)
	}
	if len(closed) != 0 {
		t.Error("a failed write left the day marked closed")
	}
}
