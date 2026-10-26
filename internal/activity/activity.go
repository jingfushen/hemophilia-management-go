// Package activity contains the side-effect-free factor activity calculations
// used when an injection record is created and when a report is rendered.
// Keeping these calculations here makes it possible to test the medical
// arithmetic independently from HTTP and database concerns.
package activity

import (
	"errors"
	"math"
)

const (
	// MaxActivityPercent matches the limit used by the legacy patient page.
	// The database column is decimal(5,2), so this value is also safely
	// representable there.
	MaxActivityPercent = 250.0
	MinActivityPercent = 0.0
)

var (
	ErrInvalidHalfLife = errors.New("half-life must be greater than zero")
	ErrInvalidWeight   = errors.New("patient weight must be greater than zero")
	ErrInvalidRecovery = errors.New("recovery rate must be greater than zero")
	ErrInvalidDose     = errors.New("injection dosage must be greater than zero")
)

// CalculationInput is the patient/injection state needed for a post-injection
// estimate. LastActivity is nil for a patient's first injection. All values
// are expressed in the same units as the original application: activity and
// recovery are percentages, dosage is IU, weight is kg, and elapsed time is in
// hours.
type CalculationInput struct {
	BaselineActivity float64
	HalfLifeHours    float64
	RecoveryRate     float64
	WeightKg         float64
	Dosage           float64
	ElapsedHours     float64
	LastActivity     *float64
}

// DecayActivity applies exponential half-life decay. Invalid/negative
// elapsed times are treated as zero so callers cannot accidentally create a
// value larger than the activity at the preceding measurement. A non-positive
// half-life is not a meaningful decay model; for this low-level pure helper we
// return the unchanged value, while CalculatePostInjectionActivity returns a
// validation error for it.
func DecayActivity(initial, elapsedHours, halfLifeHours float64) float64 {
	if !finite(initial) {
		return 0
	}
	if initial <= 0 {
		return 0
	}
	if elapsedHours <= 0 || !finite(elapsedHours) || halfLifeHours <= 0 || !finite(halfLifeHours) {
		return clamp(initial)
	}
	decayed := initial * math.Pow(2, -elapsedHours/halfLifeHours)
	if !finite(decayed) {
		return 0
	}
	return clamp(decayed)
}

// CalculatePostInjectionActivity calculates the server-owned value saved in
// injection_records.post_injection_activity. For the first injection the
// patient's baseline activity is used; subsequent injections add the new dose
// effect to the preceding activity after half-life decay. Results are always
// clamped to [0, MaxActivityPercent].
func CalculatePostInjectionActivity(input CalculationInput) (float64, error) {
	if !finite(input.BaselineActivity) || input.BaselineActivity < 0 || input.BaselineActivity > MaxActivityPercent {
		return 0, errors.New("baseline activity is outside the supported range")
	}
	if !finite(input.Dosage) || input.Dosage <= 0 {
		return 0, ErrInvalidDose
	}
	if !finite(input.RecoveryRate) || input.RecoveryRate <= 0 {
		return 0, ErrInvalidRecovery
	}
	if !finite(input.WeightKg) || input.WeightKg <= 0 {
		return 0, ErrInvalidWeight
	}
	if !finite(input.HalfLifeHours) || input.HalfLifeHours <= 0 {
		return 0, ErrInvalidHalfLife
	}
	if !finite(input.ElapsedHours) || input.ElapsedHours < 0 {
		return 0, errors.New("elapsed time cannot be negative")
	}

	// This is the same pharmacokinetic approximation used in the legacy
	// client: (IU × recovery rate / 100) / kg.
	doseEffect := (input.Dosage * input.RecoveryRate / 100) / input.WeightKg
	if !finite(doseEffect) {
		return 0, errors.New("dose effect is outside the supported range")
	}

	result := input.BaselineActivity + doseEffect
	if input.LastActivity != nil {
		if !finite(*input.LastActivity) || *input.LastActivity < 0 || *input.LastActivity > MaxActivityPercent {
			return 0, errors.New("last activity is outside the supported range")
		}
		result = DecayActivity(*input.LastActivity, input.ElapsedHours, input.HalfLifeHours) + doseEffect
	}
	return clamp(result), nil
}

// Calculate is a short alias useful to callers that already import this
// package as the patient's activity calculator.
func Calculate(input CalculationInput) (float64, error) {
	return CalculatePostInjectionActivity(input)
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func clamp(value float64) float64 {
	if !finite(value) || value <= MinActivityPercent {
		return MinActivityPercent
	}
	if value >= MaxActivityPercent {
		return MaxActivityPercent
	}
	return value
}
