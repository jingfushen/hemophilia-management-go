package apptime

import (
	"testing"
	"time"
)

func TestConfigureRejectsUnknownZone(t *testing.T) {
	original := Location()
	t.Cleanup(func() {
		mu.Lock()
		loc = original
		name = DefaultZone
		mu.Unlock()
	})
	if err := Configure("Not/AZone"); err == nil {
		t.Fatal("Configure accepted an unknown zone")
	}
}

func TestConfigureLoadsKnownZone(t *testing.T) {
	original := Location()
	t.Cleanup(func() {
		mu.Lock()
		loc = original
		name = DefaultZone
		mu.Unlock()
	})
	if err := Configure(DefaultZone); err != nil {
		t.Fatalf("Configure(%q): %v", DefaultZone, err)
	}
	if got := OffsetString(); got != "+08:00" {
		t.Fatalf("OffsetString() = %q, want +08:00", got)
	}
	if got := Location().String(); got != DefaultZone {
		t.Fatalf("Location() = %q, want %q", got, DefaultZone)
	}
}

func TestOffsetStringForFixedZones(t *testing.T) {
	if got := OffsetStringFor(time.UTC, time.Now()); got != "+00:00" {
		t.Fatalf("UTC offset = %q", got)
	}
	if got := OffsetStringFor(time.FixedZone("WEST", -5*60*60), time.Now()); got != "-05:00" {
		t.Fatalf("negative offset = %q", got)
	}
	if got := OffsetStringFor(time.FixedZone("HALF", 5*60*60+30*60), time.Now()); got != "+05:30" {
		t.Fatalf("half-hour offset = %q", got)
	}
}
