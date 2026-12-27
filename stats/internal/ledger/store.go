package ledger

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

//go:embed migrations/*.sql
var migrations embed.FS

const migrationLock = 7_301_202_412

type Source string

const (
	FromMetrics Source = "metrics"
	Estimate    Source = "estimate"
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("open ledger: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reach ledger: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	slices.Sort(names)

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
			return err
		}
		for _, name := range names {
			tag, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			sql, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("apply %s: %w", name, err)
			}
		}
		return nil
	})
}

func (s *Store) ClosedDays(ctx context.Context, from, until stats.Day) ([]stats.Day, error) {
	rows, err := s.pool.Query(ctx, `SELECT day FROM days WHERE day >= $1 AND day < $2 ORDER BY day`, from.Date(), until.Date())
	if err != nil {
		return nil, err
	}
	dates, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, err
	}
	days := make([]stats.Day, 0, len(dates))
	for _, d := range dates {
		days = append(days, stats.DayFromDate(d))
	}
	return days, nil
}

func (s *Store) WriteDay(ctx context.Context, day stats.Day, a stats.Aggregate, source Source) error {
	date := day.Date()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM days WHERE day = $1`, date); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO days (day, source) VALUES ($1, $2)`, date, string(source)); err != nil {
			return err
		}

		traffic := make([][]any, 0, len(a.Traffic))
		for _, r := range a.Traffic {
			traffic = append(traffic, []any{date, r.Repo, r.Country, string(r.Protocol), int64(r.Bytes), int64(r.Requests)})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"daily_traffic"},
			[]string{"day", "repo", "country", "protocol", "bytes", "requests"}, pgx.CopyFromRows(traffic)); err != nil {
			return fmt.Errorf("write traffic: %w", err)
		}

		var machines uint64
		for _, m := range a.Machines {
			if m.Day == day {
				machines = max(machines, m.Machines)
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO daily_machines (day, machines) VALUES ($1, $2)`, date, int64(machines)); err != nil {
			return err
		}

		countries := make([][]any, 0, len(a.CountryMachines))
		for _, c := range a.CountryMachines {
			countries = append(countries, []any{date, c.Country, int64(c.Machines)})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"daily_country_machines"},
			[]string{"day", "country", "machines"}, pgx.CopyFromRows(countries)); err != nil {
			return fmt.Errorf("write country machines: %w", err)
		}

		releases := make([][]any, 0, len(a.Releases))
		for _, r := range a.Releases {
			releases = append(releases, []any{date, r.Distro, r.Release, int64(r.Machines)})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"daily_releases"},
			[]string{"day", "distro", "release", "machines"}, pgx.CopyFromRows(releases)); err != nil {
			return fmt.Errorf("write releases: %w", err)
		}
		return nil
	})
}

func (s *Store) Aggregate(ctx context.Context, from, until stats.Day) (stats.Aggregate, error) {
	var a stats.Aggregate
	lo, hi := from.Date(), until.Date()

	rows, err := s.pool.Query(ctx, `SELECT repo, country, protocol, sum(bytes)::bigint, sum(requests)::bigint
		FROM daily_traffic WHERE day >= $1 AND day < $2 GROUP BY repo, country, protocol`, lo, hi)
	if err != nil {
		return a, err
	}
	a.Traffic, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (stats.TrafficRow, error) {
		var t stats.TrafficRow
		var protocol string
		var bytes, requests int64
		err := r.Scan(&t.Repo, &t.Country, &protocol, &bytes, &requests)
		t.Protocol, t.Bytes, t.Requests = stats.Protocol(protocol), stats.Bytes(bytes), uint64(requests)
		return t, err
	})
	if err != nil {
		return a, fmt.Errorf("read traffic: %w", err)
	}

	rows, err = s.pool.Query(ctx, `SELECT day,
			coalesce(sum(bytes) FILTER (WHERE protocol <> 'rsync'), 0)::bigint,
			coalesce(sum(bytes) FILTER (WHERE protocol = 'rsync'), 0)::bigint
		FROM daily_traffic WHERE day >= $1 AND day < $2 GROUP BY day ORDER BY day`, lo, hi)
	if err != nil {
		return a, err
	}
	a.Daily, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (stats.DailyBytes, error) {
		var day time.Time
		var http, rsync int64
		err := r.Scan(&day, &http, &rsync)
		return stats.DailyBytes{Day: stats.DayFromDate(day), HTTP: stats.Bytes(http), Rsync: stats.Bytes(rsync)}, err
	})
	if err != nil {
		return a, fmt.Errorf("read daily traffic: %w", err)
	}

	rows, err = s.pool.Query(ctx, `SELECT day, machines FROM daily_machines WHERE day >= $1 AND day < $2 ORDER BY day`, lo, hi)
	if err != nil {
		return a, err
	}
	a.Machines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (stats.DailyMachines, error) {
		var day time.Time
		var n int64
		err := r.Scan(&day, &n)
		return stats.DailyMachines{Day: stats.DayFromDate(day), Machines: uint64(n)}, err
	})
	if err != nil {
		return a, fmt.Errorf("read machines: %w", err)
	}

	rows, err = s.pool.Query(ctx, `SELECT country, sum(machines)::bigint FROM daily_country_machines
		WHERE day >= $1 AND day < $2 GROUP BY country`, lo, hi)
	if err != nil {
		return a, err
	}
	a.CountryMachines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (stats.CountryMachines, error) {
		var c stats.CountryMachines
		var n int64
		err := r.Scan(&c.Country, &n)
		c.Machines = uint64(n)
		return c, err
	})
	if err != nil {
		return a, fmt.Errorf("read country machines: %w", err)
	}

	rows, err = s.pool.Query(ctx, `SELECT distro, release, sum(machines)::bigint FROM daily_releases
		WHERE day >= $1 AND day < $2 GROUP BY distro, release`, lo, hi)
	if err != nil {
		return a, err
	}
	a.Releases, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (stats.ReleaseRow, error) {
		var rel stats.ReleaseRow
		var n int64
		err := r.Scan(&rel.Distro, &rel.Release, &n)
		rel.Machines = uint64(n)
		return rel, err
	})
	if err != nil {
		return a, fmt.Errorf("read releases: %w", err)
	}
	return a, nil
}
