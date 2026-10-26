// Package migrations contains the database migrations for the hemophilia
// service.  The migrations deliberately use information_schema instead of
// MySQL 8-only ALTER TABLE ... IF NOT EXISTS syntax so they also run on
// MySQL 5.7.
package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const schemaMigrationsTable = "schema_migrations"

// MySQL named locks are scoped to a server, so keep the name short enough for
// the MySQL 5.7 limit (64 bytes).  A fixed name intentionally serializes
// migrations across schemas on the same server as well; this is conservative
// and avoids relying on a schema name that may be unavailable on some DSNs.
const (
	migrationLockName           = "hemophilia-go:schema-migrations"
	migrationLockTimeoutSeconds = 5
)

// sqlExecutor is implemented by both *sql.DB and *sql.Conn.  The latter is
// important for migrations: GET_LOCK and RELEASE_LOCK are session-scoped, and
// keeping the migration on the same connection also avoids exhausting a pool
// configured with a single connection.
type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Migration is a single, idempotent schema migration.
//
// Up must be safe to execute against a database that has already received
// part (or all) of the migration.  MySQL DDL implicitly commits, therefore
// migrations are applied one at a time and recorded only after Up succeeds.
type Migration struct {
	Version     string
	Description string
	Up          func(context.Context, *sql.DB) error

	// upConn is used by built-in migrations so all checks and DDL share the
	// connection that owns the advisory lock.  It is intentionally private:
	// callers continue to provide the historical Up function, while built-in
	// migrations get session affinity without changing the public API.
	upConn func(context.Context, *sql.Conn) error
}

// DefaultMigrations returns a copy of the migrations used by Runner.  A copy
// is returned so callers cannot accidentally change the runner's list.
func DefaultMigrations() []Migration {
	result := make([]Migration, len(defaultMigrations))
	copy(result, defaultMigrations)
	return result
}

var defaultMigrations = []Migration{
	{
		Version:     "202609010001",
		Description: "add bleeding and DICOM fields, extend enum values, and add authentication/DICOM tables",
		Up:          applySchemaHardening,
		upConn:      applySchemaHardeningConn,
	},
}

// Runner applies the default schema migrations to DB.
type Runner struct {
	db         *sql.DB
	migrations []Migration
}

// NewRunner creates a migration runner for db.
func NewRunner(db *sql.DB) *Runner {
	return &Runner{db: db, migrations: DefaultMigrations()}
}

// Run applies all pending migrations.  Every schema change is guarded by an
// information_schema lookup.  The tracking table is useful for auditability,
// while the guards also make retrying after a partially completed DDL safe.
func (r *Runner) Run(ctx context.Context) (runErr error) {
	if r == nil || r.db == nil {
		return errors.New("migrations: database handle is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	conn, err := r.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrations: open migration connection: %w", err)
	}
	locked, err := acquireMigrationLock(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return err
	}
	if !locked {
		_ = conn.Close()
		return fmt.Errorf("migrations: acquire advisory lock %q failed", migrationLockName)
	}
	defer func() {
		// The lock belongs to conn, so RELEASE_LOCK must run before Close on
		// that exact session.  Use a background context because a cancelled
		// migration context must not strand the named lock.
		if err := releaseMigrationLock(context.Background(), conn); err != nil {
			releaseErr := fmt.Errorf("migrations: release advisory lock %q: %w", migrationLockName, err)
			if runErr == nil {
				runErr = releaseErr
			} else {
				runErr = errors.Join(runErr, releaseErr)
			}
		}
		if err := conn.Close(); err != nil {
			closeErr := fmt.Errorf("migrations: close migration connection: %w", err)
			if runErr == nil {
				runErr = closeErr
			} else {
				runErr = errors.Join(runErr, closeErr)
			}
		}
	}()

	if err := r.runLocked(ctx, conn); err != nil {
		return err
	}
	return nil
}

func acquireMigrationLock(ctx context.Context, conn *sql.Conn) (bool, error) {
	var result sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", migrationLockName, migrationLockTimeoutSeconds).Scan(&result); err != nil {
		return false, fmt.Errorf("migrations: acquire advisory lock %q: %w", migrationLockName, err)
	}
	if !result.Valid {
		return false, fmt.Errorf("migrations: acquire advisory lock %q returned NULL", migrationLockName)
	}
	switch result.Int64 {
	case 1:
		return true, nil
	case 0:
		return false, fmt.Errorf("migrations: acquire advisory lock %q timed out after %ds", migrationLockName, migrationLockTimeoutSeconds)
	default:
		return false, fmt.Errorf("migrations: acquire advisory lock %q returned unexpected value %d", migrationLockName, result.Int64)
	}
}

func releaseMigrationLock(ctx context.Context, conn *sql.Conn) error {
	var result sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT RELEASE_LOCK(?)", migrationLockName).Scan(&result); err != nil {
		return err
	}
	if !result.Valid {
		return errors.New("database returned NULL")
	}
	switch result.Int64 {
	case 1:
		return nil
	case 0:
		return errors.New("lock was not held by this connection")
	default:
		return fmt.Errorf("database returned unexpected value %d", result.Int64)
	}
}

func (r *Runner) runLocked(ctx context.Context, db sqlExecutor) error {
	if _, err := db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS `+quoteIdentifier(schemaMigrationsTable)+` (
    version VARCHAR(32) NOT NULL,
    description VARCHAR(255) NOT NULL,
    applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
		return fmt.Errorf("migrations: create tracking table: %w", err)
	}

	for _, migration := range r.migrations {
		if strings.TrimSpace(migration.Version) == "" {
			return errors.New("migrations: migration has an empty version")
		}
		if migration.Up == nil {
			return fmt.Errorf("migrations: %s has no Up function", migration.Version)
		}

		applied, err := isApplied(ctx, db, migration.Version)
		if err != nil {
			return fmt.Errorf("migrations: check %s: %w", migration.Version, err)
		}
		if applied {
			continue
		}

		var applyErr error
		if migration.upConn != nil {
			// Built-in migrations use the lock-owning session for every query.
			conn, ok := db.(*sql.Conn)
			if !ok {
				return fmt.Errorf("migrations: %s requires a connection-bound Up function", migration.Version)
			}
			applyErr = migration.upConn(ctx, conn)
		} else {
			applyErr = migration.Up(ctx, r.db)
		}
		if applyErr != nil {
			return fmt.Errorf("migrations: apply %s (%s): %w", migration.Version, migration.Description, applyErr)
		}
		// INSERT IGNORE is available in MySQL 5.7 and keeps a concurrent retry
		// from failing after the DDL itself has already completed.
		if _, err := db.ExecContext(ctx,
			"INSERT IGNORE INTO "+quoteIdentifier(schemaMigrationsTable)+" (version, description) VALUES (?, ?)",
			migration.Version, migration.Description,
		); err != nil {
			return fmt.Errorf("migrations: record %s: %w", migration.Version, err)
		}
	}
	return nil
}

// Run applies the default migrations to db.
func Run(ctx context.Context, db *sql.DB) error {
	return NewRunner(db).Run(ctx)
}

// Apply is an alias kept for callers that prefer migration terminology.
func Apply(ctx context.Context, db *sql.DB) error {
	return Run(ctx, db)
}

// Migrate is a convenience entry point for code that does not need to carry
// a request context.  Command-line callers should generally use Run with a
// context so cancellation can be propagated.
func Migrate(db *sql.DB) error {
	return Run(context.Background(), db)
}

func isApplied(ctx context.Context, db sqlExecutor, version string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM "+quoteIdentifier(schemaMigrationsTable)+" WHERE version = ?", version,
	).Scan(&count)
	return count > 0, err
}

// isApplied is retained as a Runner helper for package users that used the
// old implementation in tests.  Run itself uses the lock-owning connection.
func (r *Runner) isApplied(ctx context.Context, version string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("migrations: database handle is nil")
	}
	return isApplied(ctx, r.db, version)
}

func applySchemaHardening(ctx context.Context, db *sql.DB) error {
	return applySchemaHardeningOn(ctx, db)
}

func applySchemaHardeningConn(ctx context.Context, db *sql.Conn) error {
	return applySchemaHardeningOn(ctx, db)
}

func applySchemaHardeningOn(ctx context.Context, db sqlExecutor) error {
	// The legacy database has these tables already.  Missing legacy tables are
	// intentionally skipped: the base schema import owns creating them.  The
	// two new tables below are owned by this migration.
	if err := addColumnIfMissing(ctx, db, "patient_messages", "dicom_batch_id",
		"VARCHAR(64) DEFAULT NULL COMMENT 'DICOM影像批次ID'", "images"); err != nil {
		return err
	}
	if err := addIndexIfMissing(ctx, db, "patient_messages", "idx_dicom_batch_id", []string{"dicom_batch_id"}); err != nil {
		return err
	}

	if err := addColumnIfMissing(ctx, db, "injection_records", "bleeding_site",
		"VARCHAR(20) DEFAULT NULL COMMENT '出血部位：肩、肘、腕、髋、膝、踝、髂腰肌、其他肌肉'", ""); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, "injection_records", "bleeding_side",
		"VARCHAR(4) DEFAULT NULL COMMENT '出血侧：左、右'", ""); err != nil {
		return err
	}
	if err := ensureEnumValue(ctx, db, "injection_records", "injection_site", "手术前预防"); err != nil {
		return err
	}
	if err := ensureEnumValue(ctx, db, "login_logs", "user_type", "doctor"); err != nil {
		return err
	}

	if err := ensureLoginAttemptsTable(ctx, db); err != nil {
		return err
	}
	if err := ensurePatientDICOMImagesTable(ctx, db); err != nil {
		return err
	}

	// These composite indexes cover the high-volume patient timeline and
	// message/DICOM list queries.  addIndexIfMissing checks information_schema
	// first, so the statements are safe on every rerun.
	if err := addIndexIfMissing(ctx, db, "injection_records", "idx_patient_injection", []string{"patient_id", "injection_time"}); err != nil {
		return err
	}
	if err := addIndexIfMissing(ctx, db, "patient_messages", "idx_pm_patient_created", []string{"patient_id", "created_at"}); err != nil {
		return err
	}
	if err := addIndexIfMissing(ctx, db, "patient_dicom_images", "idx_dicom_patient_batch_status", []string{"patient_id", "upload_batch_id", "status"}); err != nil {
		return err
	}
	if err := addIndexIfMissing(ctx, db, "login_attempts", "idx_identifier_created", []string{"identifier", "created_at"}); err != nil {
		return err
	}
	return nil
}

type columnSpec struct {
	name       string
	definition string
	after      string
}

type indexSpec struct {
	name    string
	columns []string
}

var loginAttemptsColumns = []columnSpec{
	{name: "id", definition: "INT UNSIGNED NOT NULL AUTO_INCREMENT UNIQUE"},
	{name: "identifier", definition: "VARCHAR(100) NOT NULL DEFAULT ''", after: "id"},
	{name: "ip_address", definition: "VARCHAR(45) NOT NULL DEFAULT ''", after: "identifier"},
	{name: "created_at", definition: "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP", after: "ip_address"},
	{name: "locked_until", definition: "DATETIME NULL DEFAULT NULL", after: "created_at"},
}

var loginAttemptsIndexes = []indexSpec{
	{name: "idx_identifier", columns: []string{"identifier"}},
	{name: "idx_created", columns: []string{"created_at"}},
	{name: "idx_identifier_created", columns: []string{"identifier", "created_at"}},
}

var patientDICOMImagesColumns = []columnSpec{
	{name: "id", definition: "INT UNSIGNED NOT NULL AUTO_INCREMENT UNIQUE"},
	// A zero default lets MySQL add this required column to a non-empty
	// partially-created table without silently dropping existing rows.  The
	// application supplies the real patient_id on every new DICOM insert.
	{name: "patient_id", definition: "INT NOT NULL DEFAULT 0", after: "id"},
	{name: "study_instance_uid", definition: "VARCHAR(128) DEFAULT NULL", after: "patient_id"},
	{name: "series_instance_uid", definition: "VARCHAR(128) DEFAULT NULL", after: "study_instance_uid"},
	{name: "sop_instance_uid", definition: "VARCHAR(128) DEFAULT NULL", after: "series_instance_uid"},
	{name: "folder_name", definition: "VARCHAR(255) DEFAULT NULL", after: "sop_instance_uid"},
	{name: "file_name", definition: "VARCHAR(255) NOT NULL DEFAULT ''", after: "folder_name"},
	{name: "file_path", definition: "VARCHAR(500) NOT NULL DEFAULT ''", after: "file_name"},
	{name: "file_size", definition: "BIGINT UNSIGNED NOT NULL DEFAULT 0", after: "file_path"},
	{name: "file_type", definition: "VARCHAR(50) NOT NULL DEFAULT 'dicom'", after: "file_size"},
	{name: "modality", definition: "VARCHAR(16) DEFAULT NULL", after: "file_type"},
	{name: "patient_name_dicom", definition: "VARCHAR(100) DEFAULT NULL", after: "modality"},
	{name: "study_date", definition: "DATE DEFAULT NULL", after: "patient_name_dicom"},
	{name: "study_description", definition: "VARCHAR(255) DEFAULT NULL", after: "study_date"},
	{name: "series_description", definition: "VARCHAR(255) DEFAULT NULL", after: "study_description"},
	{name: "institution_name", definition: "VARCHAR(100) DEFAULT NULL", after: "series_description"},
	{name: "upload_batch_id", definition: "VARCHAR(64) NOT NULL DEFAULT ''", after: "institution_name"},
	{name: "status", definition: "ENUM('active','deleted') NOT NULL DEFAULT 'active'", after: "upload_batch_id"},
	// TEXT is nullable by default; omitting DEFAULT keeps this valid on both
	// MySQL 5.7 (which rejects explicit TEXT defaults) and MySQL 8.
	{name: "notes", definition: "TEXT", after: "status"},
	{name: "created_at", definition: "TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP", after: "notes"},
	{name: "updated_at", definition: "TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP", after: "created_at"},
}

var patientDICOMImagesIndexes = []indexSpec{
	{name: "idx_dicom_patient_id", columns: []string{"patient_id"}},
	{name: "idx_study_instance_uid", columns: []string{"study_instance_uid"}},
	{name: "idx_dicom_batch_id", columns: []string{"upload_batch_id"}},
	{name: "idx_dicom_created_at", columns: []string{"created_at"}},
	{name: "idx_modality", columns: []string{"modality"}},
	{name: "idx_dicom_patient_batch_status", columns: []string{"patient_id", "upload_batch_id", "status"}},
}

func reconcileTable(ctx context.Context, db sqlExecutor, table string, columns []columnSpec, indexes []indexSpec) error {
	for _, column := range columns {
		if err := addColumnIfMissing(ctx, db, table, column.name, column.definition, column.after); err != nil {
			return err
		}
	}
	for _, index := range indexes {
		if err := addIndexIfMissing(ctx, db, table, index.name, index.columns); err != nil {
			return err
		}
	}
	return nil
}

func ensureLoginAttemptsTable(ctx context.Context, db sqlExecutor) error {
	exists, err := tableExists(ctx, db, "login_attempts")
	if err != nil {
		return err
	}
	if !exists {
		if _, err = db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS `+quoteIdentifier("login_attempts")+` (
    id INT UNSIGNED NOT NULL AUTO_INCREMENT,
    identifier VARCHAR(100) NOT NULL,
    ip_address VARCHAR(45) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    locked_until DATETIME NULL DEFAULT NULL,
    PRIMARY KEY (id),
    KEY idx_identifier (identifier),
    KEY idx_created (created_at),
    KEY idx_identifier_created (identifier, created_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
			return fmt.Errorf("create login_attempts: %w", err)
		}
	}
	if err := reconcileTable(ctx, db, "login_attempts", loginAttemptsColumns, loginAttemptsIndexes); err != nil {
		return fmt.Errorf("reconcile login_attempts: %w", err)
	}
	return nil
}

func ensurePatientDICOMImagesTable(ctx context.Context, db sqlExecutor) error {
	exists, err := tableExists(ctx, db, "patient_dicom_images")
	if err != nil {
		return err
	}
	if !exists {
		if _, err = db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS `+quoteIdentifier("patient_dicom_images")+` (
    id INT UNSIGNED NOT NULL AUTO_INCREMENT,
    patient_id INT NOT NULL,
    study_instance_uid VARCHAR(128) DEFAULT NULL,
    series_instance_uid VARCHAR(128) DEFAULT NULL,
    sop_instance_uid VARCHAR(128) DEFAULT NULL,
    folder_name VARCHAR(255) DEFAULT NULL,
    file_name VARCHAR(255) NOT NULL,
    file_path VARCHAR(500) NOT NULL,
    file_size BIGINT UNSIGNED NOT NULL DEFAULT 0,
    file_type VARCHAR(50) NOT NULL DEFAULT 'dicom',
    modality VARCHAR(16) DEFAULT NULL,
    patient_name_dicom VARCHAR(100) DEFAULT NULL,
    study_date DATE DEFAULT NULL,
    study_description VARCHAR(255) DEFAULT NULL,
    series_description VARCHAR(255) DEFAULT NULL,
    institution_name VARCHAR(100) DEFAULT NULL,
    upload_batch_id VARCHAR(64) NOT NULL,
    status ENUM('active','deleted') NOT NULL DEFAULT 'active',
    notes TEXT,
    created_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_dicom_patient_id (patient_id),
    KEY idx_study_instance_uid (study_instance_uid),
    KEY idx_dicom_batch_id (upload_batch_id),
    KEY idx_dicom_created_at (created_at),
    KEY idx_modality (modality),
    KEY idx_dicom_patient_batch_status (patient_id, upload_batch_id, status),
    CONSTRAINT fk_patient_dicom_images_patient FOREIGN KEY (patient_id)
        REFERENCES patients (id) ON DELETE CASCADE ON UPDATE CASCADE
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
			return fmt.Errorf("create patient_dicom_images: %w", err)
		}
	}
	if err := reconcileTable(ctx, db, "patient_dicom_images", patientDICOMImagesColumns, patientDICOMImagesIndexes); err != nil {
		return fmt.Errorf("reconcile patient_dicom_images: %w", err)
	}
	return nil
}

func addColumnIfMissing(ctx context.Context, db sqlExecutor, table, column, definition, after string) error {
	exists, err := tableExists(ctx, db, table)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	hasColumn, err := columnExists(ctx, db, table, column)
	if err != nil {
		return err
	}
	if hasColumn {
		return nil
	}
	statement := "ALTER TABLE " + quoteIdentifier(table) + " ADD COLUMN " + quoteIdentifier(column) + " " + definition
	if after != "" {
		afterExists, err := columnExists(ctx, db, table, after)
		if err != nil {
			return err
		}
		if afterExists {
			statement += " AFTER " + quoteIdentifier(after)
		}
	}
	if _, err := db.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return nil
}

func addIndexIfMissing(ctx context.Context, db sqlExecutor, table, index string, columns []string) error {
	exists, err := tableExists(ctx, db, table)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	for _, column := range columns {
		has, err := columnExists(ctx, db, table, column)
		if err != nil {
			return err
		}
		if !has {
			return nil
		}
	}
	exists, err = indexOrEquivalentExists(ctx, db, table, index, columns)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	quotedColumns := make([]string, 0, len(columns))
	for _, column := range columns {
		quotedColumns = append(quotedColumns, quoteIdentifier(column))
	}
	statement := "ALTER TABLE " + quoteIdentifier(table) + " ADD INDEX " + quoteIdentifier(index) + " (" + strings.Join(quotedColumns, ", ") + ")"
	if _, err := db.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("add index %s.%s: %w", table, index, err)
	}
	return nil
}

func tableExists(ctx context.Context, db sqlExecutor, table string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.tables
WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&count)
	return count > 0, err
}

func columnExists(ctx context.Context, db sqlExecutor, table, column string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.columns
WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`, table, column).Scan(&count)
	return count > 0, err
}

func indexExists(ctx context.Context, db sqlExecutor, table, index string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.statistics
WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?`, table, index).Scan(&count)
	return count > 0, err
}

func indexOrEquivalentExists(ctx context.Context, db sqlExecutor, table, index string, columns []string) (bool, error) {
	// Checking the column signature avoids adding a redundant index when the
	// legacy schema already has the same composite index under another name
	// (for example idx_patient_time instead of idx_patient_injection).
	named, err := indexExists(ctx, db, table, index)
	if err != nil || named {
		return named, err
	}

	rows, err := db.QueryContext(ctx, `
SELECT index_name, GROUP_CONCAT(column_name ORDER BY seq_in_index SEPARATOR ',')
FROM information_schema.statistics
WHERE table_schema = DATABASE() AND table_name = ?
GROUP BY index_name`, table)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	wanted := strings.Join(columns, ",")
	for rows.Next() {
		var name, signature string
		if err := rows.Scan(&name, &signature); err != nil {
			return false, err
		}
		if signature == wanted {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}

type columnMetadata struct {
	typeName     string
	isNullable   string
	defaultValue sql.NullString
	characterSet sql.NullString
	collation    sql.NullString
	comment      string
}

func ensureEnumValue(ctx context.Context, db sqlExecutor, table, column, value string) error {
	info, exists, err := getColumnMetadata(ctx, db, table, column)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	values, ok := parseEnumType(info.typeName)
	if !ok || contains(values, value) {
		// A VARCHAR column already accepts the value.  Do not narrow it to an
		// enum merely because an old schema used a different type.
		return nil
	}
	values = append(values, value)

	var b strings.Builder
	b.WriteString("ALTER TABLE ")
	b.WriteString(quoteIdentifier(table))
	b.WriteString(" MODIFY COLUMN ")
	b.WriteString(quoteIdentifier(column))
	b.WriteString(" ENUM(")
	for i, enumValue := range values {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(mysqlStringLiteral(enumValue))
	}
	b.WriteString(")")
	if info.characterSet.Valid && isSafeIdentifier(info.characterSet.String) {
		b.WriteString(" CHARACTER SET ")
		b.WriteString(info.characterSet.String)
	}
	if info.collation.Valid && isSafeIdentifier(info.collation.String) {
		b.WriteString(" COLLATE ")
		b.WriteString(info.collation.String)
	}
	if strings.EqualFold(info.isNullable, "NO") {
		b.WriteString(" NOT NULL")
	} else {
		b.WriteString(" NULL")
	}
	if info.defaultValue.Valid {
		b.WriteString(" DEFAULT ")
		b.WriteString(mysqlStringLiteral(info.defaultValue.String))
	} else if !strings.EqualFold(info.isNullable, "NO") {
		b.WriteString(" DEFAULT NULL")
	}
	if info.comment != "" {
		b.WriteString(" COMMENT ")
		b.WriteString(mysqlStringLiteral(info.comment))
	}
	if _, err := db.ExecContext(ctx, b.String()); err != nil {
		return fmt.Errorf("extend enum %s.%s with %q: %w", table, column, value, err)
	}
	return nil
}

func getColumnMetadata(ctx context.Context, db sqlExecutor, table, column string) (columnMetadata, bool, error) {
	var (
		info                             columnMetadata
		characterSet, collation, comment sql.NullString
	)
	err := db.QueryRowContext(ctx, `
SELECT column_type, is_nullable, column_default, character_set_name,
       collation_name, column_comment
FROM information_schema.columns
WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`, table, column).
		Scan(&info.typeName, &info.isNullable, &info.defaultValue, &characterSet, &collation, &comment)
	if errors.Is(err, sql.ErrNoRows) {
		return columnMetadata{}, false, nil
	}
	if err != nil {
		return columnMetadata{}, false, err
	}
	info.characterSet = characterSet
	info.collation = collation
	info.comment = comment.String
	return info, true, nil
}

var safeIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func quoteIdentifier(identifier string) string {
	// All identifiers passed by this package are constants.  Keep this helper
	// defensive in case a future migration adds a dynamic identifier.
	if !safeIdentifierPattern.MatchString(identifier) {
		panic("migrations: unsafe SQL identifier " + identifier)
	}
	return "`" + identifier + "`"
}

func isSafeIdentifier(identifier string) bool {
	return safeIdentifierPattern.MatchString(identifier)
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// parseEnumType parses the COLUMN_TYPE format returned by information_schema,
// for example enum('规律性替代治疗','出血后治疗').  It handles MySQL backslash
// escapes so existing enum values are not lost when a value is appended.
func parseEnumType(typeName string) ([]string, bool) {
	trimmed := strings.TrimSpace(typeName)
	if len(trimmed) < len("enum()") || !strings.EqualFold(trimmed[:5], "enum(") || trimmed[len(trimmed)-1] != ')' {
		return nil, false
	}
	content := trimmed[5 : len(trimmed)-1]
	var values []string
	for i := 0; i < len(content); {
		for i < len(content) && (content[i] == ' ' || content[i] == '\t' || content[i] == ',') {
			i++
		}
		if i >= len(content) {
			break
		}
		if content[i] != '\'' {
			return nil, false
		}
		i++
		var value strings.Builder
		for i < len(content) {
			ch := content[i]
			i++
			if ch == '\'' {
				break
			}
			if ch == '\\' && i < len(content) {
				escaped := content[i]
				i++
				switch escaped {
				case '0':
					value.WriteByte(0)
				case 'b':
					value.WriteByte('\b')
				case 'n':
					value.WriteByte('\n')
				case 'r':
					value.WriteByte('\r')
				case 't':
					value.WriteByte('\t')
				case 'Z':
					value.WriteByte(26)
				default:
					value.WriteByte(escaped)
				}
				continue
			}
			value.WriteByte(ch)
		}
		values = append(values, value.String())
	}
	return values, len(values) > 0
}

func mysqlStringLiteral(value string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, ch := range value {
		switch ch {
		case 0:
			b.WriteString(`\0`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\\':
			b.WriteString(`\\`)
		case '\'':
			b.WriteString(`\'`)
		default:
			b.WriteRune(ch)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
