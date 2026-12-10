package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// istLocation is India Standard Time (UTC+5:30).
var istLocation = time.FixedZone("IST", 5*60*60+30*60)

// TodayInIST returns the current date in IST as "YYYY-MM-DD".
func TodayInIST() string {
	return time.Now().In(istLocation).Format("2006-01-02")
}

// todayInIST returns the current date in IST as "YYYY-MM-DD".
func todayInIST() string {
	return TodayInIST()
}

// Store wraps a PostgreSQL connection pool used by the application.
type Store struct {
	db *sql.DB
}

// NewStore opens a connection to PostgreSQL using a lib/pq-compatible DSN.
// Example DSNs:
//   "host=localhost port=5432 user=postgres password=secret dbname=job_email sslmode=disable"
//   "postgres://user:password@localhost:5432/dbname?sslmode=disable"
//   A full DATABASE_URL (e.g. from Cloud SQL / Heroku) also works.
func NewStore(dsn string) (*Store, error) {
	if dsn == "" {
		return nil, fmt.Errorf("empty postgres DSN")
	}

	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open postgres connection: %w", err)
	}

	sqlDB.SetMaxOpenConns(5)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("failed to ping postgres: %w", err)
	}

	return &Store{db: sqlDB}, nil
}

// Close releases the database connection pool.
func (s *Store) Close() error {
	return s.db.Close()
}

// EnsureSchema creates the supporting structures required by the counter.
// daily_count must have at most one row per date for the upsert below to work,
// so a unique index on (date) is created if it does not already exist.
func (s *Store) EnsureSchema(ctx context.Context) error {
	query := `CREATE UNIQUE INDEX IF NOT EXISTS idx_daily_count_date ON daily_count (date)`
	if _, err := s.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("failed to ensure daily_count schema: %w", err)
	}
	return nil
}

// IncrementDailyCount atomically increments the mail counter for the current day in IST.
// If no row exists for today yet, one is inserted with count = 1.
func (s *Store) IncrementDailyCount(ctx context.Context) error {
	today := todayInIST()
	query := `
INSERT INTO daily_count (date, count)
VALUES ($1, 1)
ON CONFLICT (date)
DO UPDATE SET count = daily_count.count + 1
`
	if _, err := s.db.ExecContext(ctx, query, today); err != nil {
		return fmt.Errorf("failed to increment daily count: %w", err)
	}
	return nil
}

// GetDailyCount returns the current day's count in IST and whether a row exists.
func (s *Store) GetDailyCount(ctx context.Context) (int, bool, error) {
	today := todayInIST()
	query := `SELECT count FROM daily_count WHERE date = $1`
	var count int
	err := s.db.QueryRowContext(ctx, query, today).Scan(&count)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("failed to read daily count: %w", err)
	}
	return count, true, nil
}

// DailyCountRow represents a single row from the daily_count report.
type DailyCountRow struct {
	Date  string
	Count int
}

// GetDailyCountReport returns all daily count rows ordered by date descending.
func (s *Store) GetDailyCountReport(ctx context.Context) ([]DailyCountRow, error) {
	query := `SELECT date, count FROM daily_count ORDER BY date DESC`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query daily count report: %w", err)
	}
	defer rows.Close()

	var report []DailyCountRow
	for rows.Next() {
		var r DailyCountRow
		var date time.Time
		if err := rows.Scan(&date, &r.Count); err != nil {
			return nil, fmt.Errorf("failed to scan daily count row: %w", err)
		}
		r.Date = date.Format("2006-01-02")
		report = append(report, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate daily count rows: %w", err)
	}
	return report, nil
}
