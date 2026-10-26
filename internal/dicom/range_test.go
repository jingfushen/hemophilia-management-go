package dicom

import "testing"

func TestParseRangeSingleRange(t *testing.T) {
	tests := []struct {
		name   string
		header string
		size   int64
		start  int64
		end    int64
	}{
		{name: "closed", header: "bytes=10-19", size: 100, start: 10, end: 19},
		{name: "open ended", header: "bytes=10-", size: 100, start: 10, end: 99},
		{name: "suffix", header: "bytes=-10", size: 100, start: 90, end: 99},
		{name: "suffix larger than file", header: "bytes=-1000", size: 100, start: 0, end: 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRange(tt.header, tt.size)
			if err != nil {
				t.Fatalf("ParseRange returned error: %v", err)
			}
			if got.Start != tt.start || got.End != tt.end || got.Length() != tt.end-tt.start+1 {
				t.Fatalf("range = %+v, want %d-%d", got, tt.start, tt.end)
			}
		})
	}
}

func TestParseRangeRejectsInvalidAndOutOfBounds(t *testing.T) {
	for _, header := range []string{
		"", "items=0-1", "bytes=", "bytes=0-1,2-3", "bytes=100-100", "bytes=9-100",
		"bytes=5-4", "bytes=-0", "bytes=abc-def", "bytes=--1", "bytes=0-9223372036854775808",
	} {
		if _, err := ParseRange(header, 100); err == nil {
			t.Errorf("ParseRange(%q) returned nil error", header)
		}
	}
	if _, err := ParseRange("bytes=0-1", 0); err == nil {
		t.Fatal("zero-sized file range returned nil error")
	}
}
