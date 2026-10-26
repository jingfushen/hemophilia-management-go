package migrations

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
)

func TestDefaultMigrationsAreStableAndIdempotent(t *testing.T) {
	migrations := DefaultMigrations()
	if len(migrations) != 1 {
		t.Fatalf("expected one default migration, got %d", len(migrations))
	}
	if migrations[0].Version != "202609010001" {
		t.Fatalf("unexpected migration version %q", migrations[0].Version)
	}
	if migrations[0].Up == nil {
		t.Fatal("default migration has no Up function")
	}

	// The returned slice must be independent of the package's registry.
	migrations[0].Version = "changed"
	if DefaultMigrations()[0].Version == "changed" {
		t.Fatal("DefaultMigrations returned the internal slice")
	}
}

func TestParseEnumType(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
		ok   bool
	}{
		{
			name: "legacy Chinese values",
			in:   "enum('规律性替代治疗','出血后治疗')",
			want: []string{"规律性替代治疗", "出血后治疗"},
			ok:   true,
		},
		{
			name: "escaped values",
			in:   "ENUM('a\\'b','line\\nvalue','slash\\\\value')",
			want: []string{"a'b", "line\nvalue", "slash\\value"},
			ok:   true,
		},
		{
			name: "not enum",
			in:   "varchar(20)",
			want: nil,
			ok:   false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseEnumType(test.in)
			if ok != test.ok || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("parseEnumType(%q) = %#v, %v; want %#v, %v", test.in, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestMySQLStringLiteral(t *testing.T) {
	got := mysqlStringLiteral("a'b\\c\n")
	want := "'a\\'b\\\\c\\n'"
	if got != want {
		t.Fatalf("mysqlStringLiteral() = %q, want %q", got, want)
	}
}

func TestRunAdvisoryLockFailureDoesNotRunMigration(t *testing.T) {
	store := newMigrationTestStore()
	store.lockResult = 0
	db := openMigrationTestDB(store)
	defer db.Close()

	called := false
	runner := &Runner{db: db, migrations: []Migration{{
		Version:     "test-lock-failure",
		Description: "lock failure",
		Up: func(context.Context, *sql.DB) error {
			called = true
			return nil
		},
	}}}

	err := runner.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("Run() error = %v, want an advisory-lock timeout", err)
	}
	if called {
		t.Fatal("migration ran after advisory-lock acquisition failed")
	}
	if store.countEvent("SELECT RELEASE_LOCK") != 0 {
		t.Fatal("released an advisory lock that was not acquired")
	}
}

func TestRunReleasesAdvisoryLockAndIsIdempotent(t *testing.T) {
	store := newMigrationTestStore()
	db := openMigrationTestDB(store)
	defer db.Close()

	called := 0
	runner := &Runner{db: db, migrations: []Migration{{
		Version:     "test-idempotent",
		Description: "idempotent migration",
		Up: func(context.Context, *sql.DB) error {
			called++
			return nil
		},
	}}}

	if err := runner.Run(context.Background()); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	if err := runner.Run(context.Background()); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if called != 1 {
		t.Fatalf("migration Up called %d times, want once", called)
	}
	if got := store.countEvent("SELECT GET_LOCK"); got != 2 {
		t.Fatalf("GET_LOCK calls = %d, want 2", got)
	}
	if got := store.countEvent("SELECT RELEASE_LOCK"); got != 2 {
		t.Fatalf("RELEASE_LOCK calls = %d, want 2", got)
	}
	if got := store.countEvent("INSERT IGNORE INTO `schema_migrations`"); got != 1 {
		t.Fatalf("tracking inserts = %d, want 1", got)
	}
}

func TestRunReportsAdvisoryLockReleaseFailure(t *testing.T) {
	store := newMigrationTestStore()
	store.releaseResult = 0
	db := openMigrationTestDB(store)
	defer db.Close()

	runner := &Runner{db: db, migrations: []Migration{{
		Version:     "test-release-failure",
		Description: "release failure",
		Up:          func(context.Context, *sql.DB) error { return nil },
	}}}
	if err := runner.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "release advisory lock") {
		t.Fatalf("Run() error = %v, want a lock-release error", err)
	}
}

func TestEnsureLoginAttemptsTableReconcilesExistingPartialTable(t *testing.T) {
	store := newMigrationTestStore()
	store.tables["login_attempts"] = true
	store.columns["login_attempts"] = map[string]bool{
		"identifier": true,
		"created_at": true,
	}
	store.indexes["login_attempts"] = map[string]string{
		"legacy_identifier": "identifier",
	}
	db := openMigrationTestDB(store)
	defer db.Close()

	if err := ensureLoginAttemptsTable(context.Background(), db); err != nil {
		t.Fatalf("ensureLoginAttemptsTable() error = %v", err)
	}

	for _, column := range loginAttemptsColumns {
		if !store.columns["login_attempts"][column.name] {
			t.Errorf("missing reconciled login_attempts column %q", column.name)
		}
	}
	for _, index := range loginAttemptsIndexes {
		if !hasIndexSignature(store.indexes["login_attempts"], index.columns) {
			t.Errorf("missing reconciled login_attempts index %q (%v)", index.name, index.columns)
		}
	}
	if store.countEvent("CREATE TABLE") != 0 {
		t.Fatal("reconciliation recreated an existing login_attempts table")
	}
}

func TestEnsurePatientDICOMImagesTableReconcilesExistingPartialTable(t *testing.T) {
	store := newMigrationTestStore()
	store.tables["patient_dicom_images"] = true
	store.columns["patient_dicom_images"] = map[string]bool{
		"patient_id":      true,
		"file_name":       true,
		"file_path":       true,
		"upload_batch_id": true,
		"status":          true,
	}
	store.indexes["patient_dicom_images"] = map[string]string{
		"legacy_patient": "patient_id",
	}
	db := openMigrationTestDB(store)
	defer db.Close()

	if err := ensurePatientDICOMImagesTable(context.Background(), db); err != nil {
		t.Fatalf("ensurePatientDICOMImagesTable() error = %v", err)
	}

	for _, column := range patientDICOMImagesColumns {
		if !store.columns["patient_dicom_images"][column.name] {
			t.Errorf("missing reconciled patient_dicom_images column %q", column.name)
		}
	}
	for _, index := range patientDICOMImagesIndexes {
		if !hasIndexSignature(store.indexes["patient_dicom_images"], index.columns) {
			t.Errorf("missing reconciled patient_dicom_images index %q (%v)", index.name, index.columns)
		}
	}
	if store.countEvent("CREATE TABLE") != 0 {
		t.Fatal("reconciliation recreated an existing patient_dicom_images table")
	}
}

func hasIndexSignature(indexes map[string]string, columns []string) bool {
	wanted := strings.Join(columns, ",")
	for _, signature := range indexes {
		if signature == wanted {
			return true
		}
	}
	return false
}

type migrationTestStore struct {
	mu            sync.Mutex
	lockResult    int64
	releaseResult int64
	applied       bool
	tables        map[string]bool
	columns       map[string]map[string]bool
	indexes       map[string]map[string]string
	events        []string
}

func newMigrationTestStore() *migrationTestStore {
	return &migrationTestStore{
		lockResult:    1,
		releaseResult: 1,
		tables:        make(map[string]bool),
		columns:       make(map[string]map[string]bool),
		indexes:       make(map[string]map[string]string),
	}
}

func openMigrationTestDB(store *migrationTestStore) *sql.DB {
	return sql.OpenDB(migrationTestConnector{store: store})
}

func (s *migrationTestStore) countEvent(fragment string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, event := range s.events {
		if strings.Contains(event, fragment) {
			count++
		}
	}
	return count
}

type migrationTestConnector struct {
	store *migrationTestStore
}

func (c migrationTestConnector) Connect(context.Context) (driver.Conn, error) {
	return &migrationTestConn{store: c.store}, nil
}

func (c migrationTestConnector) Driver() driver.Driver { return migrationTestDriver{} }

type migrationTestDriver struct{}

func (migrationTestDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("migration test driver requires a connector")
}

type migrationTestConn struct {
	store *migrationTestStore
}

func (c *migrationTestConn) Close() error { return nil }

func (c *migrationTestConn) Prepare(query string) (driver.Stmt, error) {
	return migrationTestStmt{conn: c, query: query}, nil
}

func (c *migrationTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by migration test driver")
}

func (c *migrationTestConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	c.store.events = append(c.store.events, query)

	lower := strings.ToLower(query)
	if strings.Contains(lower, "insert ignore into `schema_migrations`") {
		c.store.applied = true
	}
	if strings.Contains(lower, "create table if not exists") {
		if strings.Contains(lower, "`schema_migrations`") {
			c.store.tables["schema_migrations"] = true
		}
	}
	if strings.Contains(lower, "alter table") && strings.Contains(lower, "add column") {
		table, column, ok := addedIdentifier(query, "ADD COLUMN")
		if ok {
			if c.store.columns[table] == nil {
				c.store.columns[table] = make(map[string]bool)
			}
			c.store.columns[table][column] = true
		}
	}
	if strings.Contains(lower, "alter table") && strings.Contains(lower, "add index") {
		table, index, ok := addedIdentifier(query, "ADD INDEX")
		if ok {
			if c.store.indexes[table] == nil {
				c.store.indexes[table] = make(map[string]string)
			}
			c.store.indexes[table][index] = indexColumns(query)
		}
	}
	return migrationTestResult{}, nil
}

func (c *migrationTestConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	c.store.events = append(c.store.events, query)

	lower := strings.ToLower(query)
	switch {
	case strings.Contains(lower, "select get_lock"):
		return &migrationTestRows{columns: []string{"GET_LOCK"}, values: [][]driver.Value{{c.store.lockResult}}}, nil
	case strings.Contains(lower, "select release_lock"):
		return &migrationTestRows{columns: []string{"RELEASE_LOCK"}, values: [][]driver.Value{{c.store.releaseResult}}}, nil
	case strings.Contains(lower, "from `schema_migrations`"):
		var count int64
		if c.store.applied {
			count = 1
		}
		return &migrationTestRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{count}}}, nil
	case strings.Contains(lower, "from information_schema.tables"):
		table := namedValueString(args, 0)
		return &migrationTestRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{boolInt(c.store.tables[table])}}}, nil
	case strings.Contains(lower, "from information_schema.columns"):
		table, column := namedValueString(args, 0), namedValueString(args, 1)
		return &migrationTestRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{boolInt(c.store.columns[table][column])}}}, nil
	case strings.Contains(lower, "from information_schema.statistics") && strings.Contains(lower, "group by index_name"):
		table := namedValueString(args, 0)
		return &migrationTestRows{columns: []string{"index_name", "signature"}, values: indexRows(c.store.indexes[table])}, nil
	case strings.Contains(lower, "from information_schema.statistics"):
		table, index := namedValueString(args, 0), namedValueString(args, 1)
		_, exists := c.store.indexes[table][index]
		return &migrationTestRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{boolInt(exists)}}}, nil
	default:
		return nil, fmt.Errorf("migration test driver: unhandled query %q", query)
	}
}

type migrationTestStmt struct {
	conn  *migrationTestConn
	query string
}

func (s migrationTestStmt) Close() error  { return nil }
func (s migrationTestStmt) NumInput() int { return -1 }

func (s migrationTestStmt) Exec(args []driver.Value) (driver.Result, error) {
	named := make([]driver.NamedValue, len(args))
	for i, value := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: value}
	}
	return s.conn.ExecContext(context.Background(), s.query, named)
}

func (s migrationTestStmt) Query(args []driver.Value) (driver.Rows, error) {
	named := make([]driver.NamedValue, len(args))
	for i, value := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: value}
	}
	return s.conn.QueryContext(context.Background(), s.query, named)
}

func namedValueString(args []driver.NamedValue, index int) string {
	if index >= len(args) {
		return ""
	}
	return fmt.Sprint(args[index].Value)
}

func boolInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func addedIdentifier(query, keyword string) (string, string, bool) {
	tableMarker := "ALTER TABLE `"
	columnMarker := keyword + " `"
	tableStart := strings.Index(query, tableMarker)
	columnStart := strings.Index(query, columnMarker)
	if tableStart < 0 || columnStart < 0 {
		return "", "", false
	}
	tableStart += len(tableMarker)
	columnStart += len(columnMarker)
	tableEnd := strings.IndexByte(query[tableStart:], '`')
	columnEnd := strings.IndexByte(query[columnStart:], '`')
	if tableEnd < 0 || columnEnd < 0 {
		return "", "", false
	}
	return query[tableStart : tableStart+tableEnd], query[columnStart : columnStart+columnEnd], true
}

func indexColumns(query string) string {
	start := strings.LastIndex(query, "(")
	end := strings.LastIndex(query, ")")
	if start < 0 || end <= start {
		return ""
	}
	part := query[start+1 : end]
	part = strings.ReplaceAll(part, "`", "")
	part = strings.ReplaceAll(part, " ", "")
	return part
}

func indexRows(indexes map[string]string) [][]driver.Value {
	names := make([]string, 0, len(indexes))
	for name := range indexes {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := make([][]driver.Value, 0, len(names))
	for _, name := range names {
		rows = append(rows, []driver.Value{name, indexes[name]})
	}
	return rows
}

type migrationTestResult struct{}

func (migrationTestResult) LastInsertId() (int64, error) { return 0, nil }
func (migrationTestResult) RowsAffected() (int64, error) { return 0, nil }

type migrationTestRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r migrationTestRows) Columns() []string { return r.columns }
func (r migrationTestRows) Close() error      { return nil }

func (r *migrationTestRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}
