// Package apptime centralizes the application time zone.
//
// The legacy PHP application stores and displays MySQL DATETIME values as
// wall-clock time in the deployment's local zone (Asia/Shanghai in practice).
// Go's MySQL driver, however, defaults to UTC for time.Time values unless the
// DSN says otherwise, which silently shifts user supplied times by the UTC
// offset when it writes them to the database.
//
// Every DB-facing parse and format therefore goes through this package, and
// database.Open normalizes the DSN so that:
//
//   - time.Time values are read and written in the application zone, and
//   - each MySQL session uses the matching UTC offset, so NOW(), CURDATE()
//     and DATETIME columns agree with the application's wall clock.
//
// The zone is configurable with APP_TIME_ZONE and defaults to Asia/Shanghai.
package apptime

import (
	"fmt"
	"strings"
	"sync"
	"time"
	// Embed the IANA database so the default and configured zones resolve on
	// Windows and in minimal Linux images without system tzdata.
	_ "time/tzdata"
)

// DefaultZone matches both the project's locale and the legacy PHP
// application's Asia/Shanghai wall-clock convention.
const DefaultZone = "Asia/Shanghai"

var (
	mu   sync.RWMutex
	loc  = mustLoad(DefaultZone)
	name = DefaultZone
)

// mustLoad resolves a zone at package initialization. The embedded tzdata
// makes this reliable on every supported platform; UTC is only a last-resort
// fallback that keeps the DSN valid (never a silent host-local fallback).
func mustLoad(zone string) *time.Location {
	loaded, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return loaded
}

// Configure selects the application time zone. An empty value restores the
// default. The returned error is reported by the command at startup so an
// invalid APP_TIME_ZONE cannot silently fall back to another zone.
func Configure(zone string) error {
	zone = strings.TrimSpace(zone)
	if zone == "" {
		zone = DefaultZone
	}
	loaded, err := time.LoadLocation(zone)
	if err != nil {
		return fmt.Errorf("load application time zone %q: %w", zone, err)
	}
	mu.Lock()
	loc = loaded
	name = zone
	mu.Unlock()
	return nil
}

// Location returns the application time zone. It is safe for concurrent use.
func Location() *time.Location {
	mu.RLock()
	defer mu.RUnlock()
	return loc
}

// Name returns the configured IANA zone name.
func Name() string {
	mu.RLock()
	defer mu.RUnlock()
	return name
}

// OffsetString returns the current UTC offset of the application zone in the
// "+HH:MM" form accepted by MySQL's time_zone session variable.
func OffsetString() string {
	return OffsetStringFor(Location(), time.Now())
}

// OffsetStringFor formats the offset of loc at the given instant. MySQL's
// time_zone accepts a fixed offset such as '+08:00' on every supported
// version, unlike named zones which require the optional time-zone tables.
func OffsetStringFor(loc *time.Location, at time.Time) string {
	if loc == nil {
		loc = time.UTC
	}
	_, seconds := at.In(loc).Zone()
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	return fmt.Sprintf("%s%02d:%02d", sign, seconds/3600, (seconds%3600)/60)
}
