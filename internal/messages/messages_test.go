package messages

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hemophilia-go/internal/auth"
)

func TestMessageFiltersParameterizeUserValues(t *testing.T) {
	where, args := messageFilters("血液内科", "yes", "pending")
	if want := " WHERE pm.department = ? AND pm.antibody = ? AND pm.status = ?"; where != want {
		t.Fatalf("where = %q, want %q", where, want)
	}
	if len(args) != 3 || args[0] != "血液内科" || args[1] != "yes" || args[2] != "pending" {
		t.Fatalf("args = %#v", args)
	}
	where, args = messageFilters("all", "all", "all")
	if where != "" || len(args) != 0 {
		t.Fatalf("unfiltered result = %q, %#v", where, args)
	}
}

func TestParseImagesStoresJSONArray(t *testing.T) {
	images, err := parseImages(json.RawMessage(`[" /uploads/a.jpg ","https://example.test/b.png"]`))
	if err != nil {
		t.Fatal(err)
	}
	if images != `["/uploads/a.jpg","https://example.test/b.png"]` {
		t.Fatalf("images = %v", images)
	}
	if _, err := parseImages(json.RawMessage(`{"url":"not-an-array"}`)); err == nil {
		t.Fatal("expected non-array image payload to be rejected")
	}
}

func TestParseSubmitInputValidatesLegacyFields(t *testing.T) {
	body := map[string]json.RawMessage{}
	for key, value := range map[string]string{
		"patient_name": "张三", "phone": "13800138000", "province": "广东省",
		"city": "广州市", "antibody": "no", "department": "血液内科",
		"medical_insurance_type": "医保", "content": "请问如何安排复诊？",
	} {
		body[key] = json.RawMessage(`"` + value + `"`)
	}
	body["age"] = json.RawMessage(`24`)
	input, err := parseSubmitInput(body, 12, true)
	if err != nil {
		t.Fatal(err)
	}
	if input.PatientID != 12 || input.Age != 24 || input.Phone != "13800138000" {
		t.Fatalf("input = %#v", input)
	}
	body["antibody"] = json.RawMessage(`maybe`)
	if _, err := parseSubmitInput(body, 12, true); err == nil {
		t.Fatal("expected invalid antibody to be rejected")
	}
}

func TestTimestampScanPreservesLegacyFormat(t *testing.T) {
	var value timestamp
	if err := value.Scan(time.Date(2026, 9, 1, 8, 9, 10, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if value.String != "2026-09-01 08:09:10" {
		t.Fatalf("timestamp = %q", value.String)
	}
	if err := value.Scan([]byte("2026-09-01 08:09:10")); err != nil {
		t.Fatal(err)
	}
	if value.String != "2026-09-01 08:09:10" {
		t.Fatalf("string timestamp = %q", value.String)
	}
}

func TestParsePaginationDefaultsAndBounds(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/get_messages.php?page=0&limit=1000", nil)
	page, limit := parsePagination(r)
	if page != 1 || limit != 20 {
		t.Fatalf("pagination = %d/%d", page, limit)
	}
	r = httptest.NewRequest("GET", "/api/get_messages.php?page=3&limit=50", nil)
	page, limit = parsePagination(r)
	if page != 3 || limit != 50 {
		t.Fatalf("pagination = %d/%d", page, limit)
	}
}

func TestDoctorMessagesRequireActiveDoctor(t *testing.T) {
	tokens := testDoctorTokens(t)
	for _, test := range []struct {
		name string
		mode string
		want int
	}{
		{name: "active doctor can read", mode: "active", want: 200},
		{name: "disabled doctor cannot read", mode: "disabled", want: 403},
		{name: "missing doctor cannot read", mode: "missing", want: 403},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openMessageTestDB(t, test.mode)
			h := &handler{db: db, tokens: tokens}
			token, _, err := tokens.Issue(42, roleDoctor)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", "/api/get_messages.php", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()

			h.doctorList(w, r)
			if w.Code != test.want {
				t.Fatalf("status = %d, want %d; body = %s", w.Code, test.want, w.Body.String())
			}
		})
	}
}

func TestDoctorReplyRequiresActiveDoctor(t *testing.T) {
	tokens := testDoctorTokens(t)
	for _, mode := range []string{"disabled", "missing"} {
		t.Run(mode, func(t *testing.T) {
			db := openMessageTestDB(t, mode)
			h := &handler{db: db, tokens: tokens}
			token, _, err := tokens.Issue(42, roleDoctor)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/reply_message.php", strings.NewReader(
				`{"message_id":7,"doctor_id":42,"reply_content":"已收到"}`,
			))
			r.Header.Set("Authorization", "Bearer "+token)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			h.reply(w, r)
			if w.Code != 403 {
				t.Fatalf("status = %d, want 403; body = %s", w.Code, w.Body.String())
			}
		})
	}
}

func testDoctorTokens(t *testing.T) *auth.TokenManager {
	t.Helper()
	return auth.NewTokenManager(strings.Repeat("test-secret-", 4), time.Hour)
}

// messageTestDriver is a tiny in-package sqlmock equivalent.  Keeping this
// test double local avoids adding a production dependency solely for handler
// tests while still exercising database/sql QueryRow and the real handlers.
type messageTestDriver struct{}

type messageTestConn struct {
	mode string
}

type messageTestRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func openMessageTestDB(t *testing.T, mode string) *sql.DB {
	t.Helper()
	const driverName = "hemophilia-messages-handler-test"
	messageTestDriverOnce.Do(func() {
		sql.Register(driverName, messageTestDriver{})
	})
	db, err := sql.Open(driverName, mode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

var messageTestDriverOnce sync.Once

func (messageTestDriver) Open(name string) (driver.Conn, error) {
	return &messageTestConn{mode: name}, nil
}

func (c *messageTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not used by this test driver")
}

func (c *messageTestConn) Close() error { return nil }

func (c *messageTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("inactive doctor must be rejected before a transaction")
}

func (c *messageTestConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	return c.query(query), nil
}

func (c *messageTestConn) query(query string) driver.Rows {
	if strings.Contains(query, "SELECT id FROM doctors WHERE id = ? AND status = 1") {
		if c.mode != "active" {
			return &messageTestRows{columns: []string{"id"}}
		}
		return &messageTestRows{columns: []string{"id"}, values: [][]driver.Value{{int64(42)}}}
	}
	if strings.HasPrefix(strings.TrimSpace(query), "SELECT COUNT(*)") {
		return &messageTestRows{columns: []string{"COUNT(*)"}, values: [][]driver.Value{{int64(0)}}}
	}
	if strings.Contains(query, "FROM patient_messages") && strings.Contains(query, "CURDATE()") {
		return &messageTestRows{columns: []string{"total", "pending", "replied", "today_new"}, values: [][]driver.Value{{int64(0), int64(0), int64(0), int64(0)}}}
	}
	return &messageTestRows{columns: make([]string, 21)}
}

func (r *messageTestRows) Columns() []string { return r.columns }

func (r *messageTestRows) Close() error { return nil }

func (r *messageTestRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}
