package dicom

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

	"hemophilia-go/internal/auth"
)

func TestDeleteBatchSoftDeletesFirstRequest(t *testing.T) {
	script := &deleteContractDBScript{steps: []deleteContractDBStep{
		{kind: "exec", contains: "UPDATE patient_dicom_images SET status = 'deleted'", affected: 3},
	}}
	db := openDeleteContractDB(t, script)
	rr := callDeleteBatch(t, db, 42, "batch-first")

	if rr.Code != http.StatusOK {
		t.Fatalf("first delete status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	response := decodeDeleteResponse(t, rr)
	if !response.Success {
		t.Fatal("first delete response success = false, want true")
	}
	if response.Message != "影像已隐藏/按留存策略保留" {
		t.Fatalf("first delete message = %q, want retention message", response.Message)
	}
	assertDeleteData(t, response.Data, false, 3)
	script.assertDone(t)
	script.assertArgs(t, 0, int64(42), "batch-first")
}

func TestDeleteBatchRepeatedRequestIsIdempotent(t *testing.T) {
	script := &deleteContractDBScript{steps: []deleteContractDBStep{
		{kind: "exec", contains: "UPDATE patient_dicom_images SET status = 'deleted'", affected: 0},
		{kind: "query", contains: "WHERE patient_id = ? AND upload_batch_id = ? AND status = 'deleted'", columns: []string{"1"}, rows: [][]driver.Value{{int64(1)}}},
	}}
	db := openDeleteContractDB(t, script)
	rr := callDeleteBatch(t, db, 42, "batch-repeat")

	if rr.Code != http.StatusOK {
		t.Fatalf("repeated delete status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	response := decodeDeleteResponse(t, rr)
	if response.Message != "影像已隐藏/按留存策略保留" {
		t.Fatalf("repeated delete message = %q, want retention message", response.Message)
	}
	assertDeleteData(t, response.Data, true, 0)
	script.assertDone(t)
	script.assertArgs(t, 0, int64(42), "batch-repeat")
	script.assertArgs(t, 1, int64(42), "batch-repeat")
}

func TestDeleteBatchDoesNotProbeAcrossPatients(t *testing.T) {
	script := &deleteContractDBScript{steps: []deleteContractDBStep{
		{kind: "exec", contains: "WHERE patient_id = ? AND upload_batch_id = ? AND status = 'active'", affected: 0},
		{kind: "query", contains: "WHERE patient_id = ? AND upload_batch_id = ? AND status = 'deleted'", columns: []string{"1"}},
	}}
	db := openDeleteContractDB(t, script)
	rr := callDeleteBatch(t, db, 42, "patient-43-batch")

	if rr.Code != http.StatusNotFound {
		t.Fatalf("cross-patient delete status = %d, want 404; body=%s", rr.Code, rr.Body.String())
	}
	response := decodeDeleteResponse(t, rr)
	if response.Success {
		t.Fatal("cross-patient delete response success = true, want false")
	}
	script.assertDone(t)
	// Both mutation and existence check must be constrained to the caller's
	// patient, so a batch owned by patient 43 cannot be detected by patient 42.
	script.assertArgs(t, 0, int64(42), "patient-43-batch")
	script.assertArgs(t, 1, int64(42), "patient-43-batch")
}

func TestDeleteBatchMissingBatchReturnsNotFound(t *testing.T) {
	script := &deleteContractDBScript{steps: []deleteContractDBStep{
		{kind: "exec", contains: "UPDATE patient_dicom_images SET status = 'deleted'", affected: 0},
		{kind: "query", contains: "FROM patient_dicom_images", columns: []string{"1"}},
	}}
	db := openDeleteContractDB(t, script)
	rr := callDeleteBatch(t, db, 42, "batch-missing")

	if rr.Code != http.StatusNotFound {
		t.Fatalf("missing batch status = %d, want 404; body=%s", rr.Code, rr.Body.String())
	}
	response := decodeDeleteResponse(t, rr)
	if response.Success {
		t.Fatal("missing batch response success = true, want false")
	}
	script.assertDone(t)
	script.assertArgs(t, 0, int64(42), "batch-missing")
	script.assertArgs(t, 1, int64(42), "batch-missing")
}

type deleteContractResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

func callDeleteBatch(t *testing.T, db *sql.DB, patientID int64, batchID string) *httptest.ResponseRecorder {
	t.Helper()
	tokens := auth.NewTokenManager("dicom-delete-contract-secret", time.Hour)
	token, _, err := tokens.Issue(patientID, "patient")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/delete_dicom.php", strings.NewReader(fmt.Sprintf(`{"patient_id":%d,"batch_id":%q}`, patientID, batchID)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	(&server{db: db, tokens: tokens}).deleteBatch(rr, req)
	return rr
}

func decodeDeleteResponse(t *testing.T, rr *httptest.ResponseRecorder) deleteContractResponse {
	t.Helper()
	var response deleteContractResponse
	if err := json.NewDecoder(rr.Body).Decode(&response); err != nil {
		t.Fatalf("decode delete response: %v; body=%s", err, rr.Body.String())
	}
	return response
}

func assertDeleteData(t *testing.T, data map[string]any, alreadyDeleted bool, count int64) {
	t.Helper()
	if data == nil {
		t.Fatal("delete response data is nil")
	}
	if data["deletion_mode"] != "soft" {
		t.Fatalf("deletion_mode = %#v, want soft", data["deletion_mode"])
	}
	if data["purge_status"] != "retained" {
		t.Fatalf("purge_status = %#v, want retained", data["purge_status"])
	}
	if value, ok := data["already_deleted"].(bool); !ok || value != alreadyDeleted {
		t.Fatalf("already_deleted = %#v, want %v", data["already_deleted"], alreadyDeleted)
	}
	if value, ok := data["deleted_count"].(float64); !ok || int64(value) != count {
		t.Fatalf("deleted_count = %#v, want %d", data["deleted_count"], count)
	}
}

// This local driver is deliberately small: it records the SQL and arguments
// relevant to the delete contract without adding a production test dependency.
type deleteContractDBStep struct {
	kind     string
	contains string
	affected int64
	columns  []string
	rows     [][]driver.Value
}

type deleteContractDBCall struct {
	query string
	args  []driver.NamedValue
}

type deleteContractDBScript struct {
	mu    sync.Mutex
	steps []deleteContractDBStep
	calls []deleteContractDBCall
}

func (s *deleteContractDBScript) next(kind, query string, args []driver.NamedValue) (deleteContractDBStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, deleteContractDBCall{query: query, args: append([]driver.NamedValue(nil), args...)})
	if len(s.steps) == 0 {
		return deleteContractDBStep{}, fmt.Errorf("unexpected %s query: %s", kind, query)
	}
	step := s.steps[0]
	s.steps = s.steps[1:]
	if step.kind != kind || !strings.Contains(strings.ToLower(query), strings.ToLower(step.contains)) {
		return deleteContractDBStep{}, fmt.Errorf("unexpected %s query %q; want %s containing %q", kind, query, step.kind, step.contains)
	}
	return step, nil
}

func (s *deleteContractDBScript) assertDone(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.steps) != 0 {
		t.Fatalf("database script has %d unconsumed steps", len(s.steps))
	}
}

func (s *deleteContractDBScript) assertArgs(t *testing.T, index int, patientID int64, batchID string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if index >= len(s.calls) {
		t.Fatalf("database call %d missing; calls=%d", index, len(s.calls))
	}
	args := s.calls[index].args
	if len(args) != 2 || args[0].Value != patientID || args[1].Value != batchID {
		t.Fatalf("database call %d args = %#v, want [%d %q]", index, args, patientID, batchID)
	}
}

var deleteContractDriverID atomic.Uint64

func openDeleteContractDB(t *testing.T, script *deleteContractDBScript) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("hemophilia_dicom_delete_contract_%d", deleteContractDriverID.Add(1))
	sql.Register(name, deleteContractDBDriver{script: script})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type deleteContractDBDriver struct{ script *deleteContractDBScript }

func (d deleteContractDBDriver) Open(string) (driver.Conn, error) {
	return &deleteContractDBConn{script: d.script}, nil
}

type deleteContractDBConn struct{ script *deleteContractDBScript }

func (c *deleteContractDBConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not supported")
}
func (c *deleteContractDBConn) Close() error { return nil }
func (c *deleteContractDBConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not used")
}
func (c *deleteContractDBConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	step, err := c.script.next("exec", query, args)
	if err != nil {
		return nil, err
	}
	return deleteContractResult(step.affected), nil
}
func (c *deleteContractDBConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	step, err := c.script.next("query", query, args)
	if err != nil {
		return nil, err
	}
	return &deleteContractRows{columns: step.columns, rows: step.rows}, nil
}

type deleteContractResult int64

func (r deleteContractResult) LastInsertId() (int64, error) { return 0, nil }
func (r deleteContractResult) RowsAffected() (int64, error) { return int64(r), nil }

type deleteContractRows struct {
	columns []string
	rows    [][]driver.Value
	index   int
}

func (r *deleteContractRows) Columns() []string { return r.columns }
func (r *deleteContractRows) Close() error      { return nil }
func (r *deleteContractRows) Next(dest []driver.Value) error {
	if r.index >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.index])
	r.index++
	return nil
}
