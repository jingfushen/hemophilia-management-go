package auth

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// payload is intentionally untyped at the HTTP boundary. This preserves
// compatibility with the PHP endpoints, which accepted both JSON numbers and
// form-encoded numeric strings.
type payload map[string]any

func requiredString(body payload, field string) (string, error) {
	value, ok := body[field]
	if !ok {
		return "", fmt.Errorf("%s 不能为空", field)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s 格式不正确", field)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("%s 不能为空", field)
	}
	return text, nil
}

func optionalString(body payload, field string) (string, bool, error) {
	value, ok := body[field]
	if !ok || value == nil {
		return "", false, nil
	}
	text, ok := value.(string)
	if !ok {
		return "", false, fmt.Errorf("%s 格式不正确", field)
	}
	return strings.TrimSpace(text), true, nil
}

func number(value any) (float64, bool, bool) {
	switch v := value.(type) {
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0), true
	case float32:
		f := float64(v)
		return f, !math.IsNaN(f) && !math.IsInf(f, 0), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0), true
	case int:
		return float64(v), true, true
	case int8:
		return float64(v), true, true
	case int16:
		return float64(v), true, true
	case int32:
		return float64(v), true, true
	case int64:
		return float64(v), true, true
	case uint:
		return float64(v), true, true
	case uint8:
		return float64(v), true, true
	case uint16:
		return float64(v), true, true
	case uint32:
		return float64(v), true, true
	case uint64:
		f := float64(v)
		return f, !math.IsInf(f, 0), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0), true
	default:
		return 0, false, false
	}
}

func requiredNumber(body payload, field string) (float64, error) {
	value, ok := body[field]
	if !ok || value == nil {
		return 0, fmt.Errorf("%s 不能为空", field)
	}
	n, valid, supported := number(value)
	if !supported || !valid {
		return 0, fmt.Errorf("%s 格式不正确", field)
	}
	return n, nil
}

func optionalNumber(body payload, field string) (float64, bool, error) {
	value, ok := body[field]
	if !ok || value == nil {
		return 0, false, nil
	}
	if text, isString := value.(string); isString && strings.TrimSpace(text) == "" {
		return 0, false, nil
	}
	n, valid, supported := number(value)
	if !supported || !valid {
		return 0, false, fmt.Errorf("%s 格式不正确", field)
	}
	return n, true, nil
}

func integer(n float64, field string) (int64, error) {
	// Reject values outside the exact signed-int64 range before conversion.
	// The upper bound is written as 2^63 because float64 rounds MaxInt64 up
	// to that value.
	if math.Trunc(n) != n || n < -9223372036854775808.0 || n >= 9223372036854775808.0 {
		return 0, fmt.Errorf("%s 格式不正确", field)
	}
	return int64(n), nil
}

func optionalInteger(body payload, field string) (int64, bool, error) {
	n, present, err := optionalNumber(body, field)
	if err != nil || !present {
		return 0, present, err
	}
	i, err := integer(n, field)
	return i, true, err
}

func normalizeGender(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "male", "男":
		return "male", true
	case "female", "女":
		return "female", true
	default:
		return "", false
	}
}

func validPhone(phone string) bool {
	if len(phone) != 11 || phone[0] != '1' || phone[1] < '3' || phone[1] > '9' {
		return false
	}
	for _, r := range phone[2:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validRange(value, min, max float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= min && value <= max
}
