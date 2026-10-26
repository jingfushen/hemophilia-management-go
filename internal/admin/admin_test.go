package admin

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"hemophilia-go/internal/auth"
)

func TestRegisterProtectsAdminRoutesAndKeepsDoctorPatientRouteSeparate(t *testing.T) {
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	doctorToken, _, err := tokens.Issue(7, roleDoctor)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, nil, tokens)

	adminRequest := httptest.NewRequest(http.MethodGet, "/管理员/api/patients.php?action=list", nil)
	adminRequest.Header.Set("Authorization", "Bearer "+doctorToken)
	adminResponse := httptest.NewRecorder()
	mux.ServeHTTP(adminResponse, adminRequest)
	if adminResponse.Code != http.StatusForbidden {
		t.Fatalf("doctor on admin route status = %d, want 403", adminResponse.Code)
	}

	doctorRequest := httptest.NewRequest(http.MethodGet, "/医生管理系统/api/patients.php?action=list", nil)
	doctorRequest.Header.Set("Authorization", "Bearer "+doctorToken)
	doctorResponse := httptest.NewRecorder()
	mux.ServeHTTP(doctorResponse, doctorRequest)
	if doctorResponse.Code != http.StatusInternalServerError {
		t.Fatalf("doctor route with unavailable database status = %d, want 500", doctorResponse.Code)
	}

	initRequest := httptest.NewRequest(http.MethodGet, "/管理员/api/init_admin.php", nil)
	initResponse := httptest.NewRecorder()
	mux.ServeHTTP(initResponse, initRequest)
	if initResponse.Code != http.StatusNotFound {
		t.Fatalf("unexpected public init_admin route status = %d", initResponse.Code)
	}
}

func TestAdminLoginRejectsMissingCredentialsBeforeDatabaseAccess(t *testing.T) {
	h := &Handler{}
	r := httptest.NewRequest(http.MethodPost, "/管理员/api/admin.php?action=login", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	h.adminLogin(recorder, r)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestValidationRejectsUnsafeCRUDValues(t *testing.T) {
	badPhone := "123"
	name := "patient"
	if err := validatePatientInput(patientInput{Phone: &badPhone, Name: &name}, true); err == nil {
		t.Fatal("invalid patient phone accepted")
	}

	goodPhone := "13800138000"
	strongPassword := "SafePass1"
	if err := validatePatientInput(patientInput{Phone: &goodPhone, Name: &name, Password: &strongPassword}, true); err != nil {
		t.Fatalf("valid patient fields rejected: %v", err)
	}

	if err := validateDoctorInput(doctorInput{Phone: &goodPhone, Name: &name, Status: intPtr(2)}, true); err == nil {
		t.Fatal("invalid doctor status accepted")
	}
	if fields, _ := patientUpdateFields(patientInput{}); len(fields) != 0 {
		t.Fatalf("empty patient update fields = %v", fields)
	}
}

func TestComparePasswordSupportsPHPBcryptPrefix(t *testing.T) {
	hashBytes, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	hash := string(hashBytes)
	if !comparePassword(hash, "password") {
		t.Fatal("known bcrypt password did not compare")
	}
	if !comparePassword(strings.Replace(hash, "$2a$", "$2y$", 1), "password") {
		t.Fatal("PHP $2y$ bcrypt password did not compare")
	}
	if comparePassword(hash, "wrong") {
		t.Fatal("wrong password compared successfully")
	}
}

func intPtr(value int) *int { return &value }

func TestAdminLoginRejectsNonSuperAdminRoleAndAuditsFailure(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Correct1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"doctor", "nurse", "unknown"} {
		t.Run(role, func(t *testing.T) {
			dbScript := &adminDBScript{steps: []adminDBStep{
				{kind: "query", contains: "FROM login_attempts", rows: adminRows([]string{"COUNT(*)", "MAX(locked_until)"}, [][]driver.Value{{int64(0), nil}})},
				{kind: "query", contains: "FROM admins WHERE username", rows: adminRows([]string{"id", "username", "name", "role", "password"}, [][]driver.Value{{int64(9), "disabled", "Disabled", role, string(hash)}})},
				{kind: "exec", contains: "INSERT INTO login_attempts", result: adminResult(1)},
				{kind: "exec", contains: "INSERT INTO login_logs", result: adminResult(1)},
			}}
			db := openAdminScriptDB(t, dbScript)
			tokens := auth.NewTokenManager("admin-test-secret", time.Hour)
			h := &Handler{db: db, tokens: tokens}
			r := httptest.NewRequest(http.MethodPost, "/管理员/api/admin.php?action=login", strings.NewReader(`{"username":"disabled","password":"Correct1!"}`))
			r.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			h.adminLogin(response, r)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("non-super-admin role status = %d, want 401", response.Code)
			}
			if strings.Contains(response.Body.String(), "token") {
				t.Fatalf("non-super-admin role received a token: %s", response.Body.String())
			}
			if !dbScript.called("INSERT INTO login_logs") {
				t.Fatal("non-super-admin login did not create a failed audit entry")
			}
			if dbScript.called("DELETE FROM login_attempts") {
				t.Fatal("failed non-super-admin login cleared the failure counter")
			}
		})
	}
}

func TestAdminLoginRateLimitsFailuresByAccountIdentifier(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Correct1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]adminDBStep, 0, maxAdminAttempts*4)
	for attempt := 0; attempt < maxAdminAttempts; attempt++ {
		steps = append(steps,
			adminDBStep{kind: "query", contains: "FROM login_attempts", rows: adminRows([]string{"COUNT(*)", "MAX(locked_until)"}, [][]driver.Value{{int64(attempt), nil}})},
			adminDBStep{kind: "query", contains: "FROM admins WHERE username", rows: adminRows([]string{"id", "username", "name", "role", "password"}, [][]driver.Value{{int64(9), "admin", "Admin", "super_admin", string(hash)}})},
			adminDBStep{kind: "exec", contains: "INSERT INTO login_attempts", result: adminResult(1)},
			adminDBStep{kind: "exec", contains: "INSERT INTO login_logs", result: adminResult(1)},
		)
	}
	dbScript := &adminDBScript{steps: steps}
	db := openAdminScriptDB(t, dbScript)
	h := &Handler{db: db, tokens: auth.NewTokenManager("admin-test-secret", time.Hour)}
	for attempt := 1; attempt <= maxAdminAttempts; attempt++ {
		r := httptest.NewRequest(http.MethodPost, "/管理员/api/admin.php?action=login", strings.NewReader(`{"username":"admin","password":"wrong-1!"}`))
		r.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		h.adminLogin(response, r)
		want := http.StatusUnauthorized
		if attempt == maxAdminAttempts {
			want = http.StatusTooManyRequests
		}
		if response.Code != want {
			t.Fatalf("attempt %d status = %d, want %d", attempt, response.Code, want)
		}
	}
	if got := dbScript.count("INSERT INTO login_attempts"); got != maxAdminAttempts {
		t.Fatalf("recorded %d failed attempts, want %d", got, maxAdminAttempts)
	}
}

func TestSuperAdminLoginIssuesPrivilegedTokenAndAuditsSuccess(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Correct1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	dbScript := &adminDBScript{steps: []adminDBStep{
		{kind: "query", contains: "FROM login_attempts", rows: adminRows([]string{"COUNT(*)", "MAX(locked_until)"}, [][]driver.Value{{int64(0), nil}})},
		{kind: "query", contains: "FROM admins WHERE username", rows: adminRows([]string{"id", "username", "name", "role", "password"}, [][]driver.Value{{int64(9), "admin", "Admin", "super_admin", string(hash)}})},
		{kind: "exec", contains: "DELETE FROM login_attempts", result: adminResult(1)},
		{kind: "exec", contains: "INSERT INTO login_logs", result: adminResult(1)},
	}}
	db := openAdminScriptDB(t, dbScript)
	tokens := auth.NewTokenManager("admin-test-secret", time.Hour)
	h := &Handler{db: db, tokens: tokens}
	r := httptest.NewRequest(http.MethodPost, "/管理员/api/admin.php?action=login", strings.NewReader(`{"username":"admin","password":"Correct1!"}`))
	r.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	h.adminLogin(response, r)
	if response.Code != http.StatusOK {
		t.Fatalf("super-admin login status = %d, want 200 (%s)", response.Code, response.Body.String())
	}
	var envelope struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data.Token == "" {
		t.Fatal("super-admin login did not return a token")
	}
	check := httptest.NewRequest(http.MethodGet, "/管理员/api/admin.php?action=stats", nil)
	check.Header.Set("Authorization", "Bearer "+envelope.Data.Token)
	principal, err := tokens.Authenticate(check)
	if err != nil || principal.Role != roleAdmin || principal.UserID != 9 {
		t.Fatalf("issued principal = %+v, err = %v; want admin/9", principal, err)
	}
	if !dbScript.called("DELETE FROM login_attempts") || !dbScript.called("INSERT INTO login_logs") {
		t.Fatalf("successful login did not clear failures and write audit: %v", dbScript.calls)
	}
}

func TestManagedAccountPasswordRequiredAndStrongEnough(t *testing.T) {
	phone, name := "13800138000", "患者"
	for _, test := range []struct {
		name string
		pass *string
	}{
		{name: "missing", pass: nil},
		{name: "weak", pass: stringPtr("123456")},
		{name: "only letters", pass: stringPtr("password")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validatePatientInput(patientInput{Phone: &phone, Name: &name, Password: test.pass}, true); err == nil {
				t.Fatal("weak or missing password was accepted")
			}
			if err := validateDoctorInput(doctorInput{Phone: &phone, Name: &name, Password: test.pass}, true); err == nil {
				t.Fatal("weak or missing doctor password was accepted")
			}
		})
	}
	strong := "SafePass1!"
	if err := validatePatientInput(patientInput{Phone: &phone, Name: &name, Password: &strong}, true); err != nil {
		t.Fatalf("strong patient password rejected: %v", err)
	}
	if err := validateDoctorInput(doctorInput{Phone: &phone, Name: &name, Password: &strong}, true); err != nil {
		t.Fatalf("strong doctor password rejected: %v", err)
	}
}

func TestMessageReplyRejectsNonPendingMessagesInTransaction(t *testing.T) {
	for _, status := range []string{"withdrawn", "replied"} {
		t.Run(status, func(t *testing.T) {
			dbScript := &adminDBScript{steps: []adminDBStep{
				{kind: "query", contains: "SELECT status FROM patient_messages WHERE id = ? FOR UPDATE", rows: adminRows([]string{"status"}, [][]driver.Value{{status}})},
			}}
			db := openAdminScriptDB(t, dbScript)
			h := &Handler{db: db, tokens: auth.NewTokenManager("admin-test-secret", time.Hour)}
			doctorID, content := int64(7), "请按医嘱复诊"
			r := httptest.NewRequest(http.MethodPost, "/管理员/api/messages.php?action=reply&id=3", strings.NewReader(fmt.Sprintf(`{"doctor_id":%d,"reply_content":%q}`, doctorID, content)))
			r.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			h.messageReply(response, r)
			if response.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409", response.Code)
			}
			if dbScript.called("SELECT id FROM doctors") || dbScript.called("INSERT INTO doctor_replies") || dbScript.called("UPDATE patient_messages") {
				t.Fatalf("non-pending message reached a mutation: %v", dbScript.calls)
			}
			if !dbScript.rolledBack {
				t.Fatal("non-pending reply transaction was not rolled back")
			}
		})
	}
}

func TestMessageReplyRejectsMissingOrDisabledDoctor(t *testing.T) {
	dbScript := &adminDBScript{steps: []adminDBStep{
		{kind: "query", contains: "SELECT status FROM patient_messages WHERE id = ? FOR UPDATE", rows: adminRows([]string{"status"}, [][]driver.Value{{"pending"}})},
		{kind: "query", contains: "SELECT id FROM doctors WHERE id = ? AND status = 1", rows: adminRows([]string{"id"}, nil)},
	}}
	db := openAdminScriptDB(t, dbScript)
	h := &Handler{db: db, tokens: auth.NewTokenManager("admin-test-secret", time.Hour)}
	r := httptest.NewRequest(http.MethodPost, "/管理员/api/messages.php?action=reply&id=3", strings.NewReader(`{"doctor_id":7,"reply_content":"回复"}`))
	r.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	h.messageReply(response, r)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("disabled doctor status = %d, want 400", response.Code)
	}
	if dbScript.called("INSERT INTO doctor_replies") || dbScript.called("UPDATE patient_messages") {
		t.Fatalf("disabled doctor reached a mutation: %v", dbScript.calls)
	}
	if !dbScript.rolledBack {
		t.Fatal("disabled doctor transaction was not rolled back")
	}
}

func TestMessageReplyLocksAndCommitsPendingMessage(t *testing.T) {
	dbScript := &adminDBScript{steps: []adminDBStep{
		{kind: "query", contains: "SELECT status FROM patient_messages WHERE id = ? FOR UPDATE", rows: adminRows([]string{"status"}, [][]driver.Value{{"pending"}})},
		{kind: "query", contains: "SELECT id FROM doctors WHERE id = ? AND status = 1", rows: adminRows([]string{"id"}, [][]driver.Value{{int64(7)}})},
		{kind: "exec", contains: "INSERT INTO doctor_replies", result: adminResult(1)},
		{kind: "exec", contains: "UPDATE patient_messages SET status = 'replied'", result: adminResult(1)},
	}}
	db := openAdminScriptDB(t, dbScript)
	h := &Handler{db: db, tokens: auth.NewTokenManager("admin-test-secret", time.Hour)}
	r := httptest.NewRequest(http.MethodPost, "/管理员/api/messages.php?action=reply&id=3", strings.NewReader(`{"doctor_id":7,"reply_content":"回复"}`))
	r.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	h.messageReply(response, r)
	if response.Code != http.StatusOK {
		t.Fatalf("successful reply status = %d, want 200 (%s)", response.Code, response.Body.String())
	}
	if !dbScript.committed || dbScript.rolledBack {
		t.Fatalf("reply transaction commit/rollback state = %v/%v", dbScript.committed, dbScript.rolledBack)
	}
}

func stringPtr(value string) *string { return &value }

// The repository intentionally keeps production dependencies small.  This
// scripted database driver provides sqlmock-style handler tests without
// adding a test-only module dependency or touching go.mod.
type adminDBStep struct {
	kind     string
	contains string
	rows     driver.Rows
	result   driver.Result
}

type adminDBScript struct {
	mu         sync.Mutex
	steps      []adminDBStep
	calls      []string
	committed  bool
	rolledBack bool
}

func (s *adminDBScript) next(kind, query string) (adminDBStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, query)
	if len(s.steps) == 0 {
		return adminDBStep{}, fmt.Errorf("unexpected %s query: %s", kind, query)
	}
	step := s.steps[0]
	s.steps = s.steps[1:]
	if step.kind != kind || !strings.Contains(strings.ToLower(query), strings.ToLower(step.contains)) {
		return adminDBStep{}, fmt.Errorf("unexpected %s query %q; want %s containing %q", kind, query, step.kind, step.contains)
	}
	return step, nil
}

func (s *adminDBScript) called(fragment string) bool { return s.count(fragment) > 0 }

func (s *adminDBScript) count(fragment string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, call := range s.calls {
		if strings.Contains(strings.ToLower(call), strings.ToLower(fragment)) {
			n++
		}
	}
	return n
}

var adminDriverID atomic.Uint64

func openAdminScriptDB(t *testing.T, script *adminDBScript) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("hemophilia_admin_test_%d", adminDriverID.Add(1))
	sql.Register(name, adminScriptDriver{script: script})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type adminScriptDriver struct{ script *adminDBScript }

func (d adminScriptDriver) Open(string) (driver.Conn, error) {
	return &adminScriptConn{script: d.script}, nil
}

type adminScriptConn struct{ script *adminDBScript }

func (c *adminScriptConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}
func (c *adminScriptConn) Close() error              { return nil }
func (c *adminScriptConn) Begin() (driver.Tx, error) { return &adminScriptTx{script: c.script}, nil }
func (c *adminScriptConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &adminScriptTx{script: c.script}, nil
}
func (c *adminScriptConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	step, err := c.script.next("query", query)
	if err != nil {
		return nil, err
	}
	return step.rows, nil
}
func (c *adminScriptConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	step, err := c.script.next("exec", query)
	if err != nil {
		return nil, err
	}
	return step.result, nil
}

type adminScriptTx struct{ script *adminDBScript }

func (tx *adminScriptTx) Commit() error {
	tx.script.mu.Lock()
	tx.script.committed = true
	tx.script.mu.Unlock()
	return nil
}
func (tx *adminScriptTx) Rollback() error {
	tx.script.mu.Lock()
	tx.script.rolledBack = true
	tx.script.mu.Unlock()
	return nil
}

type adminRowsData struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func adminRows(columns []string, values [][]driver.Value) driver.Rows {
	return &adminRowsData{columns: columns, values: values}
}
func (r *adminRowsData) Columns() []string { return r.columns }
func (r *adminRowsData) Close() error      { return nil }
func (r *adminRowsData) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}

type adminResultValue int64

func adminResult(affected int64) driver.Result          { return adminResultValue(affected) }
func (r adminResultValue) LastInsertId() (int64, error) { return 1, nil }
func (r adminResultValue) RowsAffected() (int64, error) { return int64(r), nil }
