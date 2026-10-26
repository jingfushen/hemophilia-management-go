package auth

import (
	"encoding/json"
	"testing"
)

func TestValidationMatchesLegacyPatientRules(t *testing.T) {
	for _, phone := range []string{"13800138000", "19912345678"} {
		if !validPhone(phone) {
			t.Errorf("validPhone(%q) = false", phone)
		}
	}
	for _, phone := range []string{"12345678901", "1332274301", "1332274301x", ""} {
		if validPhone(phone) {
			t.Errorf("validPhone(%q) = true", phone)
		}
	}
	for _, value := range []string{"A", "B", "VWD"} {
		if !validHemophiliaType(value) {
			t.Errorf("validHemophiliaType(%q) = false", value)
		}
	}
	if validHemophiliaType("C") {
		t.Error("validHemophiliaType accepted C")
	}
}
func TestValidationAcceptsJSONNumbersAndFormStrings(t *testing.T) {
	var body payload
	if err := json.Unmarshal([]byte(`{"age":28,"weight":"68.5","inhibitor":0}`), &body); err != nil {
		t.Fatal(err)
	}
	age, err := requiredNumber(body, "age")
	if err != nil || age != 28 {
		t.Fatalf("age = %v/%v", age, err)
	}
	weight, err := requiredNumber(body, "weight")
	if err != nil || weight != 68.5 {
		t.Fatalf("weight = %v/%v", weight, err)
	}
	inhibitor, err := requiredNumber(body, "inhibitor")
	if err != nil || inhibitor != 0 {
		t.Fatalf("inhibitor = %v/%v", inhibitor, err)
	}
}
