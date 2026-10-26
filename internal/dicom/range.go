package dicom

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrInvalidRange = errors.New("invalid or unsatisfied byte range")

// ByteRange is one inclusive HTTP byte range.
type ByteRange struct {
	Start int64
	End   int64
}

func (r ByteRange) Length() int64 {
	if r.End < r.Start {
		return 0
	}
	return r.End - r.Start + 1
}

// ParseRange accepts exactly one bytes range. It intentionally rejects
// multiple ranges and end positions outside the file rather than silently
// clipping attacker-controlled input.
func ParseRange(header string, size int64) (ByteRange, error) {
	if size <= 0 {
		return ByteRange{}, ErrInvalidRange
	}
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(header, "bytes=") {
		return ByteRange{}, ErrInvalidRange
	}
	spec := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if spec == "" || strings.Contains(spec, ",") || strings.Count(spec, "-") != 1 {
		return ByteRange{}, ErrInvalidRange
	}
	parts := strings.SplitN(spec, "-", 2)
	left, right := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if left == "" && right == "" {
		return ByteRange{}, ErrInvalidRange
	}
	if left == "" {
		suffix, err := parseNonNegative(right)
		if err != nil || suffix <= 0 {
			return ByteRange{}, ErrInvalidRange
		}
		if suffix > size {
			suffix = size
		}
		return ByteRange{Start: size - suffix, End: size - 1}, nil
	}
	start, err := parseNonNegative(left)
	if err != nil || start >= size {
		return ByteRange{}, ErrInvalidRange
	}
	end := size - 1
	if right != "" {
		end, err = parseNonNegative(right)
		if err != nil || end < start || end >= size {
			return ByteRange{}, ErrInvalidRange
		}
	}
	return ByteRange{Start: start, End: end}, nil
}

func ParseRangeHeader(header string, size int64) (ByteRange, error) {
	return ParseRange(header, size)
}

func parseNonNegative(value string) (int64, error) {
	if value == "" || strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		return 0, ErrInvalidRange
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: %v", ErrInvalidRange, err)
	}
	return n, nil
}
