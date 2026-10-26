// Command seed creates the local demo accounts for a freshly provisioned
// deployment. It is idempotent: existing accounts are left untouched so a
// password changed through the UI is never overwritten by a later start.
//
// Passwords come from the environment so they never appear in the repository
// or in this command's output:
//
//	DEMO_PATIENT_PHONE / DEMO_PATIENT_PASSWORD
//	DEMO_DOCTOR_PHONE  / DEMO_DOCTOR_PASSWORD
//	DEMO_ADMIN_USERNAME / DEMO_ADMIN_PASSWORD
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"hemophilia-go/internal/database"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("seed demo accounts: %v", err)
	}
}

func run() error {
	dsn := strings.TrimSpace(os.Getenv("DB_DSN"))
	if dsn == "" {
		return errors.New("DB_DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := database.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	created, err := seedPatient(ctx, db)
	if err != nil {
		return err
	}
	createdDoctor, err := seedDoctor(ctx, db)
	if err != nil {
		return err
	}
	createdAdmin, err := seedAdmin(ctx, db)
	if err != nil {
		return err
	}
	log.Printf("demo accounts ready (new: patient=%t doctor=%t admin=%t)", created, createdDoctor, createdAdmin)
	return nil
}

func phoneOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func passwordOr(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if len(value) < 8 {
		return "", fmt.Errorf("%s must be at least 8 characters", name)
	}
	return value, nil
}

func hash(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func seedPatient(ctx context.Context, db *sql.DB) (bool, error) {
	phone := phoneOr("DEMO_PATIENT_PHONE", "13800000000")
	password, err := passwordOr("DEMO_PATIENT_PASSWORD")
	if err != nil {
		return false, err
	}
	var existing int64
	err = db.QueryRowContext(ctx, "SELECT id FROM patients WHERE phone = ?", phone).Scan(&existing)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("look up demo patient: %w", err)
	}
	hashed, err := hash(password)
	if err != nil {
		return false, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO patients
        (phone, password, name, gender, age, hemophilia_type, province, city,
         half_life, recovery_rate, inhibitor, baseline_activity, weight, registration_date)
        VALUES (?, ?, '演示患者', 'male', 28, 'A', '广东省', '广州市', 12, 2.0, 0, 0.5, 60, NOW())`,
		phone, hashed)
	if err != nil {
		return false, fmt.Errorf("insert demo patient: %w", err)
	}
	return true, nil
}

func seedDoctor(ctx context.Context, db *sql.DB) (bool, error) {
	phone := phoneOr("DEMO_DOCTOR_PHONE", "13900000001")
	password, err := passwordOr("DEMO_DOCTOR_PASSWORD")
	if err != nil {
		return false, err
	}
	var existing int64
	err = db.QueryRowContext(ctx, "SELECT id FROM doctors WHERE phone = ?", phone).Scan(&existing)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("look up demo doctor: %w", err)
	}
	hashed, err := hash(password)
	if err != nil {
		return false, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO doctors (phone, password, name, hospital, department, status)
        VALUES (?, ?, '演示医生', '演示医院', '血液内科', 1)`, phone, hashed)
	if err != nil {
		return false, fmt.Errorf("insert demo doctor: %w", err)
	}
	return true, nil
}

func seedAdmin(ctx context.Context, db *sql.DB) (bool, error) {
	username := phoneOr("DEMO_ADMIN_USERNAME", "admin")
	password, err := passwordOr("DEMO_ADMIN_PASSWORD")
	if err != nil {
		return false, err
	}
	var existing int64
	err = db.QueryRowContext(ctx, "SELECT id FROM admins WHERE username = ?", username).Scan(&existing)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("look up demo admin: %w", err)
	}
	hashed, err := hash(password)
	if err != nil {
		return false, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO admins (username, password, name, role)
        VALUES (?, ?, '演示管理员', 'super_admin')`, username, hashed)
	if err != nil {
		return false, fmt.Errorf("insert demo admin: %w", err)
	}
	return true, nil
}
