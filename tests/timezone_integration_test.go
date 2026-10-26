package tests

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/database"
)

// TestMySQLDATETIMERoundTripsWallClock is the regression test for the
// timezone bug that shifted injection times by the UTC offset: Go parsed the
// user supplied wall-clock time in the app zone, but the MySQL driver wrote it
// as UTC. It needs a real MySQL instance:
//
//	TEST_MYSQL_DSN='hemophilia:...@tcp(127.0.0.1:3307)/hemophilia_db?charset=utf8mb4' go test ./tests -run Timezone -v
//
// It is skipped when TEST_MYSQL_DSN is unset so the normal test suite stays
// dependency-free.
func TestMySQLDATETIMERoundTripsWallClock(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer db.Close()

	table := fmt.Sprintf("tz_roundtrip_%d", time.Now().UnixNano())
	if _, err := db.ExecContext(ctx, "CREATE TABLE `"+table+"` (id INT PRIMARY KEY, at DATETIME NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)"); err != nil {
		t.Fatalf("create test table: %v", err)
	}
	defer func() { _, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS `"+table+"`") }()

	want := time.Date(2026, 10, 26, 9, 0, 0, 0, apptime.Location())
	if _, err := db.ExecContext(ctx, "INSERT INTO `"+table+"` (id, at) VALUES (1, ?)", want); err != nil {
		t.Fatalf("insert wall-clock time: %v", err)
	}
	var got time.Time
	if err := db.QueryRowContext(ctx, "SELECT at FROM `"+table+"` WHERE id = 1").Scan(&got); err != nil {
		t.Fatalf("read wall-clock time: %v", err)
	}
	if formatted := got.Format("2006-01-02 15:04:05"); formatted != "2026-10-26 09:00:00" {
		t.Fatalf("DATETIME round trip = %s, want 2026-10-26 09:00:00 (wall clock must not shift)", formatted)
	}

	// The session zone must be pinned so NOW()/CURDATE() agree with the
	// application's wall clock even when the MySQL server runs in UTC.
	var sessionZone string
	if err := db.QueryRowContext(ctx, "SELECT @@session.time_zone").Scan(&sessionZone); err != nil {
		t.Fatalf("read session time zone: %v", err)
	}
	if sessionZone != apptime.OffsetString() {
		t.Fatalf("session time_zone = %q, want %q", sessionZone, apptime.OffsetString())
	}
	var nowFromDB time.Time
	if err := db.QueryRowContext(ctx, "SELECT NOW()").Scan(&nowFromDB); err != nil {
		t.Fatalf("read NOW(): %v", err)
	}
	drift := nowFromDB.Sub(time.Now())
	if drift < -2*time.Minute || drift > 2*time.Minute {
		t.Fatalf("NOW() drifted from application wall clock by %v (session time zone mismatch)", drift)
	}
}
