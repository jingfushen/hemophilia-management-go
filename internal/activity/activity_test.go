package activity

import (
	"math"
	"testing"
)

func TestDecayActivityAtHalfLife(t *testing.T) {
	got := DecayActivity(80, 12, 12)
	if math.Abs(got-40) > 1e-9 {
		t.Fatalf("DecayActivity() = %v, want 40", got)
	}
}

func TestDecayActivityBoundaries(t *testing.T) {
	tests := []struct {
		name    string
		initial float64
		elapsed float64
		half    float64
		want    float64
	}{
		{name: "zero initial", initial: 0, elapsed: 12, half: 12, want: 0},
		{name: "negative initial", initial: -1, elapsed: 12, half: 12, want: 0},
		{name: "zero elapsed", initial: 80, elapsed: 0, half: 12, want: 80},
		{name: "negative elapsed", initial: 80, elapsed: -1, half: 12, want: 80},
		{name: "invalid half life", initial: 80, elapsed: 12, half: 0, want: 80},
		{name: "clamp high", initial: 300, elapsed: 0, half: 12, want: 250},
		{name: "nan", initial: math.NaN(), elapsed: 1, half: 12, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DecayActivity(tt.initial, tt.elapsed, tt.half); got != tt.want {
				t.Fatalf("DecayActivity() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCalculatePostInjectionActivityFirstInjection(t *testing.T) {
	got, err := CalculatePostInjectionActivity(CalculationInput{
		BaselineActivity: 2,
		HalfLifeHours:    12,
		RecoveryRate:     200,
		WeightKg:         50,
		Dosage:           1000,
	})
	if err != nil {
		t.Fatalf("CalculatePostInjectionActivity() error = %v", err)
	}
	// 1000 IU × 200% / 100 / 50 kg = 40%; baseline adds 2%.
	if math.Abs(got-42) > 1e-9 {
		t.Fatalf("CalculatePostInjectionActivity() = %v, want 42", got)
	}
}

func TestCalculatePostInjectionActivityDecaysPriorValue(t *testing.T) {
	last := 80.0
	got, err := CalculatePostInjectionActivity(CalculationInput{
		BaselineActivity: 2,
		HalfLifeHours:    12,
		RecoveryRate:     200,
		WeightKg:         50,
		Dosage:           1000,
		ElapsedHours:     12,
		LastActivity:     &last,
	})
	if err != nil {
		t.Fatalf("CalculatePostInjectionActivity() error = %v", err)
	}
	// Previous 80% decays to 40%, then the new dose adds 40%.
	if math.Abs(got-80) > 1e-9 {
		t.Fatalf("CalculatePostInjectionActivity() = %v, want 80", got)
	}
}

func TestCalculatePostInjectionActivityClampsAndRejectsInvalidInput(t *testing.T) {
	got, err := CalculatePostInjectionActivity(CalculationInput{
		BaselineActivity: 250,
		HalfLifeHours:    12,
		RecoveryRate:     200,
		WeightKg:         1,
		Dosage:           1000,
	})
	if err != nil {
		t.Fatalf("CalculatePostInjectionActivity() error = %v", err)
	}
	if got != MaxActivityPercent {
		t.Fatalf("CalculatePostInjectionActivity() = %v, want %v", got, MaxActivityPercent)
	}

	for _, input := range []CalculationInput{
		{HalfLifeHours: 0, RecoveryRate: 200, WeightKg: 50, Dosage: 100},
		{HalfLifeHours: 12, RecoveryRate: 0, WeightKg: 50, Dosage: 100},
		{HalfLifeHours: 12, RecoveryRate: 200, WeightKg: 0, Dosage: 100},
		{HalfLifeHours: 12, RecoveryRate: 200, WeightKg: 50, Dosage: 0},
	} {
		if _, err := CalculatePostInjectionActivity(input); err == nil {
			t.Fatalf("CalculatePostInjectionActivity(%+v) expected validation error", input)
		}
	}
}
