package database

import (
	"context"
	"strings"
	"testing"
	"time"

	mysql "github.com/go-sql-driver/mysql"
)

func TestOpenRequiresDSN(t *testing.T) {
	if db, err := Open(context.Background(), ""); err == nil || db != nil {
		t.Fatalf("Open with an empty DSN = db %v, err %v; want an error", db, err)
	}
}

func TestPingRejectsNilDatabase(t *testing.T) {
	if err := Ping(context.Background(), nil); err == nil {
		t.Fatal("Ping(nil) returned nil error")
	}
}

func TestNormalizeDSNPinsApplicationZone(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	dsn, err := NormalizeDSN("user:pass@tcp(127.0.0.1:3306)/hemophilia?charset=utf8mb4", loc)
	if err != nil {
		t.Fatalf("NormalizeDSN: %v", err)
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("parse normalized DSN: %v", err)
	}
	if !parsed.ParseTime {
		t.Fatal("parseTime was not enabled")
	}
	if parsed.Loc == nil || parsed.Loc.String() != "Asia/Shanghai" {
		t.Fatalf("Loc = %v, want Asia/Shanghai", parsed.Loc)
	}
	if got := parsed.Params["time_zone"]; got != "'+08:00'" {
		t.Fatalf("time_zone = %q, want '+08:00'", got)
	}
}

func TestNormalizeDSNRespectsExplicitSessionZone(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	dsn, err := NormalizeDSN("user:pass@tcp(127.0.0.1:3306)/hemophilia?time_zone=%27%2B09%3A00%27", loc)
	if err != nil {
		t.Fatalf("NormalizeDSN: %v", err)
	}
	if !strings.Contains(dsn, "time_zone=%27%2B09%3A00%27") {
		t.Fatalf("explicit time_zone was overwritten: %s", dsn)
	}
}

func TestNormalizeDSNRejectsInvalidDSN(t *testing.T) {
	if _, err := NormalizeDSN("not a dsn", time.UTC); err == nil {
		t.Fatal("NormalizeDSN accepted an invalid DSN")
	}
}
