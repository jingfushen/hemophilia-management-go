// Package database owns the service's database/sql setup.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/config"

	mysql "github.com/go-sql-driver/mysql"
)

// PoolDefaults keep a runaway client from exhausting the MySQL server's
// connection limit while still allowing ordinary concurrent page/API use.
const (
	defaultMaxOpenConns    = 25
	defaultMaxIdleConns    = 25
	defaultConnMaxLifetime = 30 * time.Minute
	defaultConnMaxIdleTime = 5 * time.Minute
)

// Open opens a MySQL database and verifies that it is reachable before
// returning. The caller owns the returned database and must close it.
//
// The DSN is normalized before use: parseTime is enabled, the driver location
// and the session time_zone are pinned to the application zone. This keeps
// DATETIME values (and NOW()/CURDATE()) as wall-clock time in that zone
// instead of silently converting them to UTC.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	return OpenWithLocation(ctx, dsn, apptime.Location())
}

// OpenWithConfig is the configuration-oriented form used by the command
// package. It intentionally has the same open-and-ping semantics as Open.
func OpenWithConfig(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	return Open(ctx, cfg.DBDSN)
}

// OpenWithLocation opens a MySQL database using the supplied location for
// DATETIME values. It exists for tests and embedders that need a different
// zone; production callers use Open, which follows APP_TIME_ZONE.
func OpenWithLocation(ctx context.Context, dsn string, loc *time.Location) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("database DSN is empty")
	}
	normalized, err := NormalizeDSN(dsn, loc)
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	db, err := sql.Open("mysql", normalized)
	if err != nil {
		return nil, fmt.Errorf("open mysql database: %w", err)
	}
	db.SetMaxOpenConns(defaultMaxOpenConns)
	db.SetMaxIdleConns(defaultMaxIdleConns)
	db.SetConnMaxLifetime(defaultConnMaxLifetime)
	db.SetConnMaxIdleTime(defaultConnMaxIdleTime)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql database: %w", err)
	}
	return db, nil
}

// NormalizeDSN forces parseTime, the driver location and the MySQL session
// time zone to the application zone. An explicit time_zone DSN parameter is
// preserved, so an operator can still opt into a different session zone; the
// returned location is the Go-side interpretation of the same values.
func NormalizeDSN(dsn string, loc *time.Location) (string, error) {
	if loc == nil {
		loc = time.UTC
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		return "", fmt.Errorf("parse mysql DSN: %w", err)
	}
	parsed.ParseTime = true
	parsed.Loc = loc
	if parsed.Params == nil {
		parsed.Params = make(map[string]string)
	}
	if _, present := parsed.Params["time_zone"]; !present {
		// The driver sends parameter values verbatim after URL decoding, so
		// the offset must carry MySQL string quotes.
		parsed.Params["time_zone"] = "'" + apptime.OffsetStringFor(loc, time.Now()) + "'"
	}
	return parsed.FormatDSN(), nil
}

// Ping verifies an existing database connection. It is useful for readiness
// checks and keeps database/sql details out of HTTP feature packages.
func Ping(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping mysql database: %w", err)
	}
	return nil
}
