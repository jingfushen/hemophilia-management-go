package injections

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"hemophilia-go/internal/activity"
	"hemophilia-go/internal/auth"
)

func str(value string) *string { return &value }

func TestRequestToConcreteValidatesTimeDoseFactorAndTreatment(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.Local)
	dose := 1000.0
	factor := "VIII"
	treatment := "规律性替代治疗"
	patientID := int64(1)
	when := "2026-09-01 11:30:00"
	input, err := requestToConcrete(recordRequest{
		PatientID: &patientID, InjectionTime: &when, InjectionDosage: &dose,
		FactorType: &factor, InjectionSite: &treatment,
	}, now)
	if err != nil {
		t.Fatalf("requestToConcrete() error = %v", err)
	}
	if input.PatientID != 1 || input.InjectionDosage != 1000 || input.FactorType != "VIII" {
		t.Fatalf("requestToConcrete() = %+v", input)
	}

	badTime := "not-a-time"
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &badTime, InjectionDosage: &dose, FactorType: &factor, InjectionSite: &treatment}, now); err == nil {
		t.Fatal("invalid time should be rejected")
	}
	future := "2026-09-01 13:00:00"
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &future, InjectionDosage: &dose, FactorType: &factor, InjectionSite: &treatment}, now); err == nil {
		t.Fatal("future time should be rejected")
	}
	zero := 0.0
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &when, InjectionDosage: &zero, FactorType: &factor, InjectionSite: &treatment}, now); err == nil {
		t.Fatal("zero dose should be rejected")
	}
	nan := math.NaN()
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &when, InjectionDosage: &nan, FactorType: &factor, InjectionSite: &treatment}, now); err == nil {
		t.Fatal("NaN dose should be rejected")
	}
	badFactor := "VII"
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &when, InjectionDosage: &dose, FactorType: &badFactor, InjectionSite: &treatment}, now); err == nil {
		t.Fatal("invalid factor should be rejected")
	}
	badTreatment := "其他"
	if _, err := requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &when, InjectionDosage: &dose, FactorType: &factor, InjectionSite: &badTreatment}, now); err == nil {
		t.Fatal("invalid treatment should be rejected")
	}
}

func TestValidateBleedingRequiresValidSiteAndSideOnlyForBleedingTreatment(t *testing.T) {
	if err := validateBleeding("规律性替代治疗", nil, nil); err != nil {
		t.Fatalf("regular treatment should not need bleeding details: %v", err)
	}
	if err := validateBleeding("规律性替代治疗", str("肘"), nil); err == nil {
		t.Fatal("bleeding details on regular treatment should be rejected")
	}
	if err := validateBleeding("出血后治疗", nil, str("左")); err != nil {
		t.Fatalf("optional bleeding site should be accepted: %v", err)
	}
	if err := validateBleeding("出血后治疗", str("未知"), str("左")); err == nil {
		t.Fatal("invalid bleeding site should be rejected")
	}
	if err := validateBleeding("出血后治疗", str("肘"), str("中")); err == nil {
		t.Fatal("invalid bleeding side should be rejected")
	}
	if err := validateBleeding("出血后治疗", str("肘"), str("左")); err != nil {
		t.Fatalf("valid bleeding details rejected: %v", err)
	}
}

func TestParseInjectionTimeSupportsLegacyAndRFC3339(t *testing.T) {
	for _, value := range []string{"2026-01-01 08:30:00", "2026-01-01T08:30:00", "2026-01-01T08:30:00+08:00"} {
		if _, err := parseInjectionTime(value); err != nil {
			t.Errorf("parseInjectionTime(%q) error = %v", value, err)
		}
	}
}

func TestRecalculatePostActivitiesUsesDoseAndOrderedTime(t *testing.T) {
	patient := patientProfile{
		HalfLifeHours:    12,
		RecoveryRate:     200,
		BaselineActivity: 2,
		WeightKg:         50,
	}
	base := time.Date(2026, 9, 1, 8, 0, 0, 0, time.Local)
	records := []calculationRecord{
		{ID: 1, InjectionTime: base, Dosage: 1000},
		{ID: 2, InjectionTime: base.Add(12 * time.Hour), Dosage: 1000},
	}
	if err := recalculatePostActivities(patient, records); err != nil {
		t.Fatalf("initial recalculation: %v", err)
	}
	if math.Abs(records[0].PostActivity-42) > 1e-9 {
		t.Fatalf("first activity = %v, want 42", records[0].PostActivity)
	}
	if math.Abs(records[1].PostActivity-61) > 1e-9 {
		t.Fatalf("second activity = %v, want 61", records[1].PostActivity)
	}

	// A dosage edit changes the edited value and every later value. Moving the
	// second record before the original first record also changes the chain
	// order; the pure calculator sorts the same state used by updateRecord.
	records[1].InjectionTime = base.Add(-6 * time.Hour)
	records[1].Dosage = 2000
	if err := recalculatePostActivities(patient, records); err != nil {
		t.Fatalf("edited recalculation: %v", err)
	}
	if records[0].ID != 2 || records[1].ID != 1 {
		t.Fatalf("records were not reordered by injection time: %+v", records)
	}
	if math.Abs(records[0].PostActivity-82) > 1e-9 {
		t.Fatalf("edited first activity = %v, want 82", records[0].PostActivity)
	}
	wantLater := activityValue(82, 6, 12, 1000, 200, 50)
	if math.Abs(records[1].PostActivity-wantLater) > 1e-9 {
		t.Fatalf("edited later activity = %v, want %v", records[1].PostActivity, wantLater)
	}
}

func activityValue(previous float64, elapsed, halfLife, dose, recovery, weight float64) float64 {
	last := previous
	value, err := activity.CalculatePostInjectionActivity(activity.CalculationInput{
		HalfLifeHours: halfLife, RecoveryRate: recovery, WeightKg: weight,
		Dosage: dose, ElapsedHours: elapsed, LastActivity: &last,
	})
	if err != nil {
		panic(err)
	}
	return value
}

func TestDisabledDoctorCannotReadReport(t *testing.T) {
	driverName := "injections-test-disabled-doctor"
	registerDisabledDoctorDriver.Do(func() {
		sql.Register(driverName, disabledDoctorDriver{})
	})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()
	tokens := auth.NewTokenManager("injections-test-secret", time.Hour)
	token, _, err := tokens.Issue(42, "doctor")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/export_pdf.php?patient_id=7", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	(&Handler{db: db, tokens: tokens}).handleReport(response, req)
	if response.Code != http.StatusForbidden {
		t.Fatalf("disabled doctor report status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

var registerDisabledDoctorDriver sync.Once

// The production package intentionally depends on *sql.DB, so this tiny
// driver keeps the authorization regression test self-contained without
// adding a test-only module dependency. It returns no doctor row, modelling a
// disabled/nonexistent doctor while leaving the report tables untouched.
type disabledDoctorDriver struct{}

func (disabledDoctorDriver) Open(string) (driver.Conn, error) {
	return disabledDoctorConn{}, nil
}

type disabledDoctorConn struct{}

func (disabledDoctorConn) Prepare(string) (driver.Stmt, error) { return disabledDoctorStmt{}, nil }
func (disabledDoctorConn) Close() error                        { return nil }
func (disabledDoctorConn) Begin() (driver.Tx, error)           { return disabledDoctorTx{}, nil }

func (disabledDoctorConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &disabledDoctorRows{}, nil
}

type disabledDoctorStmt struct{}

func (disabledDoctorStmt) Close() error  { return nil }
func (disabledDoctorStmt) NumInput() int { return -1 }
func (disabledDoctorStmt) Exec([]driver.Value) (driver.Result, error) {
	return disabledDoctorResult{}, nil
}
func (disabledDoctorStmt) Query([]driver.Value) (driver.Rows, error) {
	return &disabledDoctorRows{}, nil
}

type disabledDoctorTx struct{}

func (disabledDoctorTx) Commit() error   { return nil }
func (disabledDoctorTx) Rollback() error { return nil }

type disabledDoctorResult struct{}

func (disabledDoctorResult) LastInsertId() (int64, error) { return 0, nil }
func (disabledDoctorResult) RowsAffected() (int64, error) { return 0, nil }

type disabledDoctorRows struct{}

func (*disabledDoctorRows) Columns() []string { return []string{"id"} }
func (*disabledDoctorRows) Close() error      { return nil }
func (*disabledDoctorRows) Next([]driver.Value) error {
	return io.EOF
}
