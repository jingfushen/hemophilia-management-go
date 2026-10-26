// Package injections implements the injection-record API and its legacy PHP
// compatible routes.
package injections

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"hemophilia-go/internal/activity"
	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/httpx"
)

const (
	maxJSONBody = 1 << 20
	maxPageSize = 100
)

var (
	errPatientNotFound = errors.New("patient not found")
	validFactors       = map[string]bool{"VIII": true, "IX": true, "VWF": true}
	validTreatments    = map[string]bool{
		"规律性替代治疗": true,
		"出血后治疗":   true,
		"手术前预防":   true,
	}
	validBleedingSites = map[string]bool{
		"肩": true, "肘": true, "腕": true, "髋": true,
		"膝": true, "踝": true, "髂腰肌": true, "其他肌肉": true,
	}
	validBleedingSides = map[string]bool{"左": true, "右": true}
)

// Handler owns the database and authentication dependencies for this module.
// It is intentionally constructed through Register so the server can share
// one *sql.DB and one TokenManager across all features.
type Handler struct {
	db     *sql.DB
	tokens *auth.TokenManager
	now    func() time.Time
}

func (h *Handler) currentTime() time.Time {
	if h != nil && h.now != nil {
		return h.now()
	}
	return time.Now()
}

// Record is the JSON representation shared by patient and doctor views.
type Record struct {
	ID                    int64   `json:"id"`
	PatientID             int64   `json:"patient_id"`
	PatientName           string  `json:"patient_name,omitempty"`
	InjectionTime         string  `json:"injection_time"`
	InjectionDosage       float64 `json:"injection_dosage"`
	FactorType            string  `json:"factor_type"`
	PostInjectionActivity float64 `json:"post_injection_activity"`
	InjectionSite         string  `json:"injection_site"`
	BleedingSite          *string `json:"bleeding_site,omitempty"`
	BleedingSide          *string `json:"bleeding_side,omitempty"`
	Notes                 *string `json:"notes,omitempty"`
	RecordedBy            *string `json:"recorded_by,omitempty"`
	CreatedAt             string  `json:"created_at,omitempty"`
}

// recordRequest uses pointers so updates can distinguish an omitted field
// from an explicitly supplied zero/null value.
type recordRequest struct {
	PatientID       *int64   `json:"patient_id"`
	RecordID        *int64   `json:"record_id"`
	InjectionTime   *string  `json:"injection_time"`
	InjectionDosage *float64 `json:"injection_dosage"`
	FactorType      *string  `json:"factor_type"`
	// PostInjectionActivity is accepted for old clients but deliberately never
	// trusted. The create path calculates this value from server-side state.
	PostInjectionActivity *float64 `json:"post_injection_activity"`
	InjectionSite         *string  `json:"injection_site"`
	BleedingSite          *string  `json:"bleeding_site"`
	BleedingSide          *string  `json:"bleeding_side"`
	Notes                 *string  `json:"notes"`
}

type concreteInput struct {
	PatientID       int64
	InjectionTime   time.Time
	InjectionDosage float64
	FactorType      string
	InjectionSite   string
	BleedingSite    *string
	BleedingSide    *string
	Notes           *string
}

type patientProfile struct {
	ID               int64
	HalfLifeHours    float64
	RecoveryRate     float64
	BaselineActivity float64
	WeightKg         float64
}

// calculationRecord contains only the fields needed to recompute the
// server-owned post_injection_activity value. Keeping this separate from
// Record also makes it harder for a client-provided representation to enter
// the calculation path.
type calculationRecord struct {
	ID            int64
	InjectionTime time.Time
	Dosage        float64
	PostActivity  float64
}

// Register adds all patient, doctor, report, and legacy PHP-compatible paths
// owned by this feature. Existing static HTML and PHP files remain untouched.
func Register(mux *http.ServeMux, db *sql.DB, tokens *auth.TokenManager) {
	if mux == nil {
		return
	}
	h := &Handler{db: db, tokens: tokens, now: time.Now}

	add := func(paths []string, fn http.HandlerFunc) {
		for _, path := range paths {
			mux.HandleFunc(path, fn)
		}
	}
	add([]string{"/api/add_injection_record.php", "/患者注射与活性动态/api/add_injection_record.php"}, h.handleAdd)
	add([]string{"/api/get_injection_records.php", "/患者注射与活性动态/api/get_injection_records.php"}, h.handleGet)
	add([]string{"/api/update_injection_record.php", "/患者注射与活性动态/api/update_injection_record.php"}, h.handleUpdate)
	add([]string{"/api/delete_injection_record.php", "/患者注射与活性动态/api/delete_injection_record.php"}, h.handleDelete)
	add([]string{"/医生管理系统/api/records.php"}, h.handleManagement)
	add([]string{"/api/export_pdf.php", "/患者注射与活性动态/api/export_pdf.php", "/api/print_report.php", "/患者注射与活性动态/api/print_report.php"}, h.handleReport)
}

func (h *Handler) handleAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	if !h.requireActiveDoctorJSON(w, r, principal) {
		return
	}
	var req recordRequest
	if !h.decode(w, r, &req) {
		return
	}
	patientID, ok := h.authorizedPatientID(w, principal, req.PatientID)
	if !ok {
		return
	}
	input, err := requestToConcrete(req, h.currentTime())
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	input.PatientID = patientID
	id, postActivity, err := h.insertRecord(r.Context(), principal, input)
	if err != nil {
		h.writeDBError(w, err, "记录添加失败")
		return
	}
	httpx.JSON(w, http.StatusCreated, true, "记录添加成功", map[string]any{
		"id": id, "post_injection_activity": postActivity,
	})
}

func (h *Handler) handleGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	if !h.requireActiveDoctorJSON(w, r, principal) {
		return
	}
	requested, err := optionalInt64(r.URL.Query().Get("patient_id"))
	if err != nil {
		jsonError(w, http.StatusBadRequest, "患者ID无效")
		return
	}
	patientID, ok := h.authorizedPatientID(w, principal, requested)
	if !ok {
		return
	}
	records, err := h.recordsForPatient(r.Context(), patientID, false)
	if err != nil {
		h.writeDBError(w, err, "获取失败，请稍后重试")
		return
	}
	httpx.JSON(w, http.StatusOK, true, "获取成功", records)
}

func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch {
		jsonError(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	if !h.requireActiveDoctorJSON(w, r, principal) {
		return
	}
	var req recordRequest
	if !h.decode(w, r, &req) {
		return
	}
	recordID, err := recordIDFromRequest(r, req)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "记录ID无效")
		return
	}
	existing, err := h.recordByID(r.Context(), recordID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, http.StatusNotFound, "记录不存在")
		} else {
			h.writeDBError(w, err, "更新失败，请稍后重试")
		}
		return
	}
	if !h.canAccessRecord(w, principal, existing.PatientID, "修改") {
		return
	}
	if req.PatientID != nil && *req.PatientID != existing.PatientID {
		jsonError(w, http.StatusForbidden, "不能修改其他患者的记录")
		return
	}
	input, err := mergedInput(existing, req, h.currentTime())
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := h.updateRecord(r.Context(), principal, recordID, existing.PatientID, input); err != nil {
		h.writeDBError(w, err, "更新失败，请稍后重试")
		return
	}
	httpx.JSON(w, http.StatusOK, true, "记录更新成功", map[string]any{"id": recordID})
}

func (h *Handler) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		jsonError(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	if !h.requireActiveDoctorJSON(w, r, principal) {
		return
	}
	var req recordRequest
	if r.Method == http.MethodPost && !h.decode(w, r, &req) {
		return
	}
	recordID, err := recordIDFromRequest(r, req)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "记录ID无效")
		return
	}
	existing, err := h.recordByID(r.Context(), recordID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, http.StatusNotFound, "记录不存在")
		} else {
			h.writeDBError(w, err, "删除失败，请稍后重试")
		}
		return
	}
	if !h.canAccessRecord(w, principal, existing.PatientID, "删除") {
		return
	}
	query := "DELETE FROM injection_records WHERE id = ?"
	args := []any{recordID}
	if role(principal) == "patient" {
		query += " AND patient_id = ?"
		args = append(args, principal.UserID)
	}
	result, err := h.db.ExecContext(r.Context(), query, args...)
	if err != nil {
		h.writeDBError(w, err, "删除失败，请稍后重试")
		return
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		jsonError(w, http.StatusNotFound, "记录不存在或无权限删除")
		return
	}
	httpx.JSON(w, http.StatusOK, true, "记录删除成功", map[string]any{"id": recordID})
}

func (h *Handler) handleManagement(w http.ResponseWriter, r *http.Request) {
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	if role(principal) != "doctor" && role(principal) != "admin" {
		jsonError(w, http.StatusForbidden, "仅医生或管理员可访问管理记录")
		return
	}
	action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
	// Report actions perform the HTML-aware status check inside
	// handleReportAuthorized. All other management actions are checked here,
	// keeping one current-doctor lookup per request while still covering direct
	// report routes.
	if action != "report" && action != "print" && action != "html" && !h.requireActiveDoctorJSON(w, r, principal) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		switch action {
		case "list", "":
			h.managementList(w, r)
		case "patient":
			h.managementPatient(w, r)
		case "detail":
			h.managementDetail(w, r)
		case "stats":
			h.managementStats(w, r)
		case "report", "print", "html":
			h.handleReportAuthorized(w, r, principal)
		default:
			jsonError(w, http.StatusBadRequest, "未知操作")
		}
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		switch action {
		case "create":
			h.managementCreate(w, r, principal)
		case "update":
			h.managementUpdate(w, r, principal)
		default:
			jsonError(w, http.StatusBadRequest, "未知操作")
		}
	case http.MethodDelete:
		if action != "delete" && action != "" {
			jsonError(w, http.StatusBadRequest, "未知操作")
			return
		}
		h.managementDelete(w, r, principal)
	default:
		jsonError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}

func (h *Handler) managementList(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := pageValues(r)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	where, args, err := managementFilters(r)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	var total int64
	countQuery := "SELECT COUNT(*) FROM injection_records ir JOIN patients p ON ir.patient_id = p.id " + where
	if err := h.db.QueryRowContext(r.Context(), countQuery, args...).Scan(&total); err != nil {
		h.writeDBError(w, err, "获取注射记录失败")
		return
	}
	query := `SELECT ir.id, ir.patient_id, p.name,
        DATE_FORMAT(ir.injection_time, '%Y-%m-%d %H:%i:%s'), ir.injection_dosage,
        ir.factor_type, ir.post_injection_activity, ir.injection_site,
        ir.bleeding_site, ir.bleeding_side, ir.notes, ir.recorded_by,
        DATE_FORMAT(ir.created_at, '%Y-%m-%d %H:%i:%s')
        FROM injection_records ir JOIN patients p ON ir.patient_id = p.id ` + where +
		" ORDER BY ir.injection_time DESC, ir.id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any(nil), args...), pageSize, (page-1)*pageSize)
	records, err := h.queryRecords(r.Context(), query, listArgs...)
	if err != nil {
		h.writeDBError(w, err, "获取注射记录失败")
		return
	}
	httpx.JSON(w, http.StatusOK, true, "获取成功", map[string]any{
		"list": records, "total": total, "page": page, "pageSize": pageSize,
	})
}

func (h *Handler) managementPatient(w http.ResponseWriter, r *http.Request) {
	patientID, err := requiredQueryInt64(r, "patientId", "patient_id")
	if err != nil || patientID <= 0 {
		jsonError(w, http.StatusBadRequest, "患者ID不能为空")
		return
	}
	records, err := h.recordsForPatient(r.Context(), patientID, true)
	if err != nil {
		h.writeDBError(w, err, "获取患者注射记录失败")
		return
	}
	httpx.JSON(w, http.StatusOK, true, "获取成功", records)
}

func (h *Handler) managementDetail(w http.ResponseWriter, r *http.Request) {
	id, err := requiredQueryInt64(r, "id")
	if err != nil || id <= 0 {
		jsonError(w, http.StatusBadRequest, "记录ID不能为空")
		return
	}
	record, err := h.recordByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, http.StatusNotFound, "记录不存在")
		} else {
			h.writeDBError(w, err, "获取记录详情失败")
		}
		return
	}
	httpx.JSON(w, http.StatusOK, true, "获取成功", record)
}

func (h *Handler) managementStats(w http.ResponseWriter, r *http.Request) {
	var total, today int64
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM injection_records").Scan(&total); err != nil {
		h.writeDBError(w, err, "获取统计数据失败")
		return
	}
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM injection_records WHERE injection_time >= CURDATE() AND injection_time < CURDATE() + INTERVAL 1 DAY").Scan(&today); err != nil {
		h.writeDBError(w, err, "获取统计数据失败")
		return
	}
	typeStats := []map[string]any{}
	rows, err := h.db.QueryContext(r.Context(), "SELECT factor_type, COUNT(*) FROM injection_records GROUP BY factor_type ORDER BY factor_type")
	if err != nil {
		h.writeDBError(w, err, "获取统计数据失败")
		return
	}
	for rows.Next() {
		var factor string
		var count int64
		if err := rows.Scan(&factor, &count); err != nil {
			_ = rows.Close()
			h.writeDBError(w, err, "获取统计数据失败")
			return
		}
		typeStats = append(typeStats, map[string]any{"factor_type": factor, "count": count})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		h.writeDBError(w, err, "获取统计数据失败")
		return
	}
	_ = rows.Close()
	weekStats := []map[string]any{}
	rows, err = h.db.QueryContext(r.Context(), "SELECT DATE(injection_time), COUNT(*) FROM injection_records WHERE injection_time >= DATE_SUB(NOW(), INTERVAL 7 DAY) GROUP BY DATE(injection_time) ORDER BY DATE(injection_time) DESC")
	if err != nil {
		h.writeDBError(w, err, "获取统计数据失败")
		return
	}
	for rows.Next() {
		var date string
		var count int64
		if err := rows.Scan(&date, &count); err != nil {
			_ = rows.Close()
			h.writeDBError(w, err, "获取统计数据失败")
			return
		}
		weekStats = append(weekStats, map[string]any{"date": date, "count": count})
	}
	_ = rows.Close()
	httpx.JSON(w, http.StatusOK, true, "获取成功", map[string]any{
		"totalRecords": total, "todayRecords": today,
		"typeStats": typeStats, "weekStats": weekStats,
	})
}

func (h *Handler) managementCreate(w http.ResponseWriter, r *http.Request, principal auth.Principal) {
	var req recordRequest
	if !h.decode(w, r, &req) {
		return
	}
	if req.PatientID == nil || *req.PatientID <= 0 {
		jsonError(w, http.StatusUnprocessableEntity, "患者ID不能为空")
		return
	}
	input, err := requestToConcrete(req, h.currentTime())
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	input.PatientID = *req.PatientID
	id, post, err := h.insertRecord(r.Context(), principal, input)
	if err != nil {
		h.writeDBError(w, err, "创建注射记录失败")
		return
	}
	httpx.JSON(w, http.StatusCreated, true, "注射记录创建成功", map[string]any{"id": id, "post_injection_activity": post})
}

func (h *Handler) managementUpdate(w http.ResponseWriter, r *http.Request, principal auth.Principal) {
	// The common update handler already allows doctors/admins, and also checks
	// the record's patient_id in the database. Keeping one implementation avoids
	// a management-only code path that could accidentally skip validation.
	h.handleUpdate(w, r)
}

func (h *Handler) managementDelete(w http.ResponseWriter, r *http.Request, principal auth.Principal) {
	h.handleDelete(w, r)
}

func (h *Handler) insertRecord(ctx context.Context, principal auth.Principal, input concreteInput) (int64, float64, error) {
	patient, err := h.patient(ctx, input.PatientID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, fmt.Errorf("%w: %w", errPatientNotFound, err)
		}
		return 0, 0, err
	}
	lastTime, lastActivity, hasLast, err := h.priorRecord(ctx, input.PatientID, input.InjectionTime)
	if err != nil {
		return 0, 0, err
	}
	calc := activity.CalculationInput{
		BaselineActivity: patient.BaselineActivity,
		HalfLifeHours:    patient.HalfLifeHours,
		RecoveryRate:     patient.RecoveryRate,
		WeightKg:         patient.WeightKg,
		Dosage:           input.InjectionDosage,
	}
	if hasLast {
		elapsed := input.InjectionTime.Sub(lastTime).Hours()
		calc.ElapsedHours = elapsed
		calc.LastActivity = &lastActivity
	}
	post, err := activity.CalculatePostInjectionActivity(calc)
	if err != nil {
		return 0, 0, fmt.Errorf("patient activity configuration: %w", err)
	}
	recordedBy := role(principal)
	result, err := h.db.ExecContext(ctx, `INSERT INTO injection_records
        (patient_id, injection_time, injection_dosage, factor_type,
         post_injection_activity, injection_site, bleeding_site, bleeding_side,
         notes, recorded_by, created_at, updated_at)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		input.PatientID, input.InjectionTime, input.InjectionDosage, input.FactorType,
		post, input.InjectionSite, nullableString(input.BleedingSite),
		nullableString(input.BleedingSide), nullableString(input.Notes), recordedBy)
	if err != nil {
		return 0, 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, 0, err
	}
	return id, post, nil
}

func (h *Handler) updateRecord(ctx context.Context, principal auth.Principal, id, patientID int64, input concreteInput) error {
	// Every update recomputes the whole patient's ordered chain. Changing a
	// timestamp can move a record before or after other records, so recalculating
	// only the edited row would leave downstream derived values stale. The
	// patient and all of the patient's records are locked for the duration of
	// the calculation and writes; a calculation or SQL error rolls back the
	// complete update and therefore never commits a stale derived value.
	_ = principal
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	patient, err := patientFromQueryRower(ctx, tx, patientID, true)
	if err != nil {
		return err
	}
	records, targetFound, err := lockedCalculationRecords(ctx, tx, patientID, id)
	if err != nil {
		return err
	}
	if !targetFound {
		return sql.ErrNoRows
	}

	for i := range records {
		if records[i].ID == id {
			records[i].InjectionTime = input.InjectionTime
			records[i].Dosage = input.InjectionDosage
		}
	}
	if err := recalculatePostActivities(patient, records); err != nil {
		return fmt.Errorf("recalculate patient activity: %w", err)
	}

	_, err = tx.ExecContext(ctx, `UPDATE injection_records SET injection_time = ?, injection_dosage = ?,
		factor_type = ?, post_injection_activity = ?, injection_site = ?, bleeding_site = ?, bleeding_side = ?,
		notes = ?, updated_at = NOW() WHERE id = ? AND patient_id = ?`,
		input.InjectionTime, input.InjectionDosage, input.FactorType, activityForRecord(records, id),
		input.InjectionSite, nullableString(input.BleedingSite), nullableString(input.BleedingSide),
		nullableString(input.Notes), id, patientID)
	if err != nil {
		return err
	}
	for _, record := range records {
		if record.ID == id {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE injection_records SET post_injection_activity = ?, updated_at = NOW() WHERE id = ? AND patient_id = ?",
			record.PostActivity, record.ID, patientID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

func (h *Handler) patient(ctx context.Context, patientID int64) (patientProfile, error) {
	return patientFromQueryRower(ctx, h.db, patientID, false)
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func patientFromQueryRower(ctx context.Context, q queryRower, patientID int64, forUpdate bool) (patientProfile, error) {
	var p patientProfile
	var half, recovery, baseline, weight sql.NullFloat64
	query := `SELECT id, half_life, recovery_rate,
		baseline_activity, weight FROM patients WHERE id = ?`
	if forUpdate {
		query += " FOR UPDATE"
	}
	err := q.QueryRowContext(ctx, query, patientID).
		Scan(&p.ID, &half, &recovery, &baseline, &weight)
	if err != nil {
		return patientProfile{}, err
	}
	p.HalfLifeHours, p.RecoveryRate, p.BaselineActivity, p.WeightKg = half.Float64, recovery.Float64, baseline.Float64, weight.Float64
	return p, nil
}

func lockedCalculationRecords(ctx context.Context, tx *sql.Tx, patientID, targetID int64) ([]calculationRecord, bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, injection_time, injection_dosage
		FROM injection_records WHERE patient_id = ? ORDER BY injection_time ASC, id ASC FOR UPDATE`, patientID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	records := make([]calculationRecord, 0)
	targetFound := false
	for rows.Next() {
		var record calculationRecord
		var rawTime, rawDose any
		if err := rows.Scan(&record.ID, &rawTime, &rawDose); err != nil {
			return nil, false, err
		}
		record.InjectionTime, err = parseDBTime(rawTime)
		if err != nil {
			return nil, false, err
		}
		record.Dosage = number(rawDose)
		if record.ID == targetID {
			targetFound = true
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return records, targetFound, nil
}

func recalculatePostActivities(patient patientProfile, records []calculationRecord) error {
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].InjectionTime.Equal(records[j].InjectionTime) {
			return records[i].ID < records[j].ID
		}
		return records[i].InjectionTime.Before(records[j].InjectionTime)
	})
	var previousTime time.Time
	var previousActivity float64
	for i := range records {
		calc := activity.CalculationInput{
			BaselineActivity: patient.BaselineActivity,
			HalfLifeHours:    patient.HalfLifeHours,
			RecoveryRate:     patient.RecoveryRate,
			WeightKg:         patient.WeightKg,
			Dosage:           records[i].Dosage,
		}
		if i > 0 {
			elapsed := records[i].InjectionTime.Sub(previousTime).Hours()
			calc.ElapsedHours = elapsed
			calc.LastActivity = &previousActivity
		}
		post, err := activity.CalculatePostInjectionActivity(calc)
		if err != nil {
			return err
		}
		records[i].PostActivity = post
		previousTime = records[i].InjectionTime
		previousActivity = post
	}
	return nil
}

func activityForRecord(records []calculationRecord, id int64) float64 {
	for _, record := range records {
		if record.ID == id {
			return record.PostActivity
		}
	}
	return 0
}

func (h *Handler) priorRecord(ctx context.Context, patientID int64, injectionTime time.Time) (time.Time, float64, bool, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT injection_time, post_injection_activity
        FROM injection_records WHERE patient_id = ? AND injection_time <= ?
        ORDER BY injection_time DESC, id DESC LIMIT 1`, patientID, injectionTime)
	if err != nil {
		return time.Time{}, 0, false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return time.Time{}, 0, false, rows.Err()
	}
	var rawTime, rawActivity any
	if err := rows.Scan(&rawTime, &rawActivity); err != nil {
		return time.Time{}, 0, false, err
	}
	parsed, err := parseDBTime(rawTime)
	if err != nil {
		return time.Time{}, 0, false, err
	}
	return parsed, number(rawActivity), true, nil
}

func (h *Handler) recordsForPatient(ctx context.Context, patientID int64, includePatientName bool) ([]Record, error) {
	columns := `id, patient_id, '' AS patient_name, DATE_FORMAT(injection_time, '%Y-%m-%d %H:%i:%s'),
        injection_dosage, factor_type, post_injection_activity, injection_site,
        bleeding_site, bleeding_side, notes, recorded_by,
        DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s')`
	query := "SELECT " + columns + " FROM injection_records WHERE patient_id = ? ORDER BY injection_time ASC, id ASC"
	if includePatientName {
		query = `SELECT ir.id, ir.patient_id, p.name,
            DATE_FORMAT(ir.injection_time, '%Y-%m-%d %H:%i:%s'), ir.injection_dosage,
            ir.factor_type, ir.post_injection_activity, ir.injection_site,
            ir.bleeding_site, ir.bleeding_side, ir.notes, ir.recorded_by,
            DATE_FORMAT(ir.created_at, '%Y-%m-%d %H:%i:%s')
            FROM injection_records ir JOIN patients p ON ir.patient_id = p.id
            WHERE ir.patient_id = ? ORDER BY ir.injection_time ASC, ir.id ASC`
	}
	return h.queryRecords(ctx, query, patientID)
}

func (h *Handler) recordByID(ctx context.Context, id int64) (Record, error) {
	query := `SELECT ir.id, ir.patient_id, p.name,
        DATE_FORMAT(ir.injection_time, '%Y-%m-%d %H:%i:%s'), ir.injection_dosage,
        ir.factor_type, ir.post_injection_activity, ir.injection_site,
        ir.bleeding_site, ir.bleeding_side, ir.notes, ir.recorded_by,
        DATE_FORMAT(ir.created_at, '%Y-%m-%d %H:%i:%s')
        FROM injection_records ir JOIN patients p ON ir.patient_id = p.id WHERE ir.id = ?`
	records, err := h.queryRecords(ctx, query, id)
	if err != nil {
		return Record{}, err
	}
	if len(records) == 0 {
		return Record{}, sql.ErrNoRows
	}
	return records[0], nil
}

func (h *Handler) queryRecords(ctx context.Context, query string, args ...any) ([]Record, error) {
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Record, 0)
	for rows.Next() {
		record, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func scanRecord(rows *sql.Rows) (Record, error) {
	var record Record
	var rawTime, rawDose, rawPost, rawCreated any
	if err := rows.Scan(&record.ID, &record.PatientID, &record.PatientName,
		&rawTime, &rawDose, &record.FactorType, &rawPost, &record.InjectionSite,
		&record.BleedingSite, &record.BleedingSide, &record.Notes, &record.RecordedBy,
		&rawCreated); err != nil {
		return Record{}, err
	}
	record.InjectionTime = formatDBValue(rawTime)
	record.CreatedAt = formatDBValue(rawCreated)
	record.InjectionDosage = number(rawDose)
	record.PostInjectionActivity = number(rawPost)
	return record, nil
}

func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	if h.tokens == nil {
		jsonError(w, http.StatusInternalServerError, "认证服务未配置")
		return auth.Principal{}, false
	}
	principal, err := h.tokens.Authenticate(r)
	if err != nil || principal.UserID <= 0 {
		jsonError(w, http.StatusUnauthorized, "请先登录")
		return auth.Principal{}, false
	}
	return principal, true
}

// activeDoctor checks the role subject against the current doctors table on
// every request. A signed token is not enough: deactivating a doctor must
// immediately revoke access to injection records and reports, including old
// tokens that remain cryptographically valid until expiry.
func (h *Handler) activeDoctor(ctx context.Context, principal auth.Principal) (bool, error) {
	if role(principal) != "doctor" {
		return true, nil
	}
	if h.db == nil {
		return false, errors.New("database is not configured")
	}
	var doctorID int64
	err := h.db.QueryRowContext(ctx,
		"SELECT id FROM doctors WHERE id = ? AND status = 1", principal.UserID).Scan(&doctorID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return doctorID == principal.UserID, nil
}

func (h *Handler) requireActiveDoctorJSON(w http.ResponseWriter, r *http.Request, principal auth.Principal) bool {
	active, err := h.activeDoctor(r.Context(), principal)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "认证状态暂时不可用")
		return false
	}
	if !active {
		jsonError(w, http.StatusForbidden, "医生账户已禁用或不存在")
		return false
	}
	return true
}

func (h *Handler) requireActiveDoctorHTML(w http.ResponseWriter, r *http.Request, principal auth.Principal) bool {
	active, err := h.activeDoctor(r.Context(), principal)
	if err != nil {
		htmlError(w, http.StatusInternalServerError, "认证状态暂时不可用")
		return false
	}
	if !active {
		htmlError(w, http.StatusForbidden, "医生账户已禁用或不存在")
		return false
	}
	return true
}

func (h *Handler) authorizedPatientID(w http.ResponseWriter, principal auth.Principal, requested *int64) (int64, bool) {
	if role(principal) == "patient" {
		if requested != nil && *requested != principal.UserID {
			jsonError(w, http.StatusForbidden, "只能操作自己的记录")
			return 0, false
		}
		return principal.UserID, true
	}
	if role(principal) != "doctor" && role(principal) != "admin" {
		jsonError(w, http.StatusForbidden, "无权访问注射记录")
		return 0, false
	}
	if requested == nil || *requested <= 0 {
		jsonError(w, http.StatusBadRequest, "患者ID不能为空")
		return 0, false
	}
	return *requested, true
}

func (h *Handler) canAccessRecord(w http.ResponseWriter, principal auth.Principal, patientID int64, operation string) bool {
	switch role(principal) {
	case "doctor", "admin":
		return true
	case "patient":
		if principal.UserID == patientID {
			return true
		}
		jsonError(w, http.StatusForbidden, "只能"+operation+"自己的记录")
		return false
	default:
		jsonError(w, http.StatusForbidden, "无权"+operation+"注射记录")
		return false
	}
}

func (h *Handler) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		htmlError(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	h.handleReportAuthorized(w, r, principal)
}

func (h *Handler) handleReportAuthorized(w http.ResponseWriter, r *http.Request, principal auth.Principal) {
	if !h.requireActiveDoctorHTML(w, r, principal) {
		return
	}
	patientID, err := requiredQueryInt64(r, "patient_id", "patientId")
	if err != nil || patientID <= 0 {
		htmlError(w, http.StatusBadRequest, "患者ID无效")
		return
	}
	if role(principal) == "patient" && principal.UserID != patientID {
		htmlError(w, http.StatusForbidden, "只能查看自己的报告")
		return
	}
	if role(principal) != "patient" && role(principal) != "doctor" && role(principal) != "admin" {
		htmlError(w, http.StatusForbidden, "无权查看报告")
		return
	}
	patient, err := h.patientReportData(r.Context(), patientID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			htmlError(w, http.StatusNotFound, "患者不存在")
		} else {
			htmlError(w, http.StatusInternalServerError, "报告数据暂时不可用")
		}
		return
	}
	records, err := h.recordsForPatient(r.Context(), patientID, false)
	if err != nil {
		htmlError(w, http.StatusInternalServerError, "报告数据暂时不可用")
		return
	}
	writeReport(w, patient, records, h.currentTime())
}

type reportPatient struct {
	ID               int64
	Name             string
	Phone            string
	Gender           string
	Age              int64
	Weight           float64
	HemophiliaType   string
	HalfLife         float64
	BaselineActivity float64
	RecoveryRate     float64
	Inhibitor        bool
}

func (h *Handler) patientReportData(ctx context.Context, id int64) (reportPatient, error) {
	var p reportPatient
	var weight, half, baseline, recovery sql.NullFloat64
	var inhibitor bool
	err := h.db.QueryRowContext(ctx, `SELECT id, name, phone, gender, age, weight,
        hemophilia_type, half_life, baseline_activity, recovery_rate, inhibitor
        FROM patients WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Phone, &p.Gender, &p.Age, &weight, &p.HemophiliaType,
			&half, &baseline, &recovery, &inhibitor)
	if err != nil {
		return reportPatient{}, err
	}
	p.Weight, p.HalfLife, p.BaselineActivity, p.RecoveryRate = weight.Float64, half.Float64, baseline.Float64, recovery.Float64
	p.Inhibitor = inhibitor
	return p, nil
}

func writeReport(w http.ResponseWriter, patient reportPatient, records []Record, generated time.Time) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	name := html.EscapeString(patient.Name)
	gender := patient.Gender
	if gender == "male" {
		gender = "男"
	} else if gender == "female" {
		gender = "女"
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>注射记录报告 - `)
	b.WriteString(name)
	b.WriteString(`</title><style>@page{size:A4;margin:15mm 10mm}body{font-family:Arial,"Microsoft YaHei",sans-serif;color:#333;max-width:210mm;margin:0 auto;padding:20px;line-height:1.6}.report-header{text-align:center;border-bottom:2px solid #667eea;margin-bottom:18px}.report-header h1{color:#667eea}.patient-card{display:grid;grid-template-columns:repeat(4,1fr);border:1px solid #e6e8ef;border-radius:8px;margin-bottom:18px}.patient-card div{padding:8px;border-bottom:1px solid #eee}.label{color:#777;font-size:12px}.value{font-weight:600}table{width:100%;border-collapse:collapse}th,td{border:1px solid #ddd;padding:7px;text-align:left}th{background:#f3f5ff}@media print{button{display:none}}</style></head><body><section class="report-header"><h1>注射记录报告</h1><div>生成时间：`)
	b.WriteString(html.EscapeString(generated.Format("2006-01-02 15:04")))
	b.WriteString(`</div></section><section class="patient-card">`)
	reportField(&b, "患者姓名", name)
	reportField(&b, "患者ID", strconv.FormatInt(patient.ID, 10))
	reportField(&b, "性别", html.EscapeString(gender))
	reportField(&b, "年龄", strconv.FormatInt(patient.Age, 10))
	reportField(&b, "血友病类型", html.EscapeString(patient.HemophiliaType))
	reportField(&b, "体重", fmt.Sprintf("%.2f kg", patient.Weight))
	reportField(&b, "半衰期", fmt.Sprintf("%.2f 小时", patient.HalfLife))
	reportField(&b, "基础活性", fmt.Sprintf("%.2f%%", patient.BaselineActivity))
	reportField(&b, "回收率", fmt.Sprintf("%.2f%%", patient.RecoveryRate))
	reportField(&b, "抑制物", map[bool]string{true: "有", false: "无"}[patient.Inhibitor])
	b.WriteString(`</section>`)
	totalDose, averageActivity := 0.0, 0.0
	for _, record := range records {
		totalDose += record.InjectionDosage
		averageActivity += record.PostInjectionActivity
	}
	if len(records) > 0 {
		averageActivity /= float64(len(records))
	}
	lastInjection := "无记录"
	if len(records) > 0 {
		lastInjection = records[len(records)-1].InjectionTime
	}
	b.WriteString(`<section class="patient-card"><div><span class="label">注射次数</span><br><span class="value">`)
	b.WriteString(strconv.Itoa(len(records)))
	b.WriteString(`</span></div><div><span class="label">累计剂量</span><br><span class="value">`)
	b.WriteString(fmt.Sprintf("%.2f IU", totalDose))
	b.WriteString(`</span></div><div><span class="label">平均注射后活性</span><br><span class="value">`)
	b.WriteString(fmt.Sprintf("%.2f%%", averageActivity))
	b.WriteString(`</span></div><div><span class="label">最近一次注射</span><br><span class="value">`)
	b.WriteString(html.EscapeString(lastInjection))
	b.WriteString(`</span></div></section><h2>注射记录</h2><table><thead><tr><th>时间</th><th>剂量(IU)</th><th>因子</th><th>注射后活性(%)</th><th>治疗类型</th><th>出血部位</th><th>备注</th></tr></thead><tbody>`)
	// Patient APIs retain their legacy ASC ordering; reports historically show
	// the newest entry first, so render this list in reverse here.
	for i := len(records) - 1; i >= 0; i-- {
		record := records[i]
		b.WriteString("<tr><td>")
		b.WriteString(html.EscapeString(record.InjectionTime))
		b.WriteString("</td><td>")
		b.WriteString(fmt.Sprintf("%.2f", record.InjectionDosage))
		b.WriteString("</td><td>")
		b.WriteString(html.EscapeString(record.FactorType))
		b.WriteString("</td><td>")
		b.WriteString(fmt.Sprintf("%.2f", record.PostInjectionActivity))
		b.WriteString("</td><td>")
		b.WriteString(html.EscapeString(record.InjectionSite))
		b.WriteString("</td><td>")
		bleed := ""
		if record.BleedingSite != nil {
			bleed = *record.BleedingSite
			if record.BleedingSide != nil {
				bleed = *record.BleedingSide + bleed
			}
		}
		b.WriteString(html.EscapeString(bleed))
		b.WriteString("</td><td>")
		if record.Notes != nil {
			b.WriteString(html.EscapeString(*record.Notes))
		}
		b.WriteString("</td></tr>")
	}
	b.WriteString(`</tbody></table><p>本报告由系统根据注射记录生成，仅供医疗人员参考。</p></body></html>`)
	_, _ = w.Write([]byte(b.String()))
}

func reportField(b *strings.Builder, label, value string) {
	b.WriteString(`<div><span class="label">`)
	b.WriteString(html.EscapeString(label))
	b.WriteString(`</span><br><span class="value">`)
	b.WriteString(value)
	b.WriteString(`</span></div>`)
}

func requestToConcrete(req recordRequest, now time.Time) (concreteInput, error) {
	if req.PatientID == nil || *req.PatientID <= 0 {
		return concreteInput{}, errors.New("患者ID无效")
	}
	if req.InjectionTime == nil {
		return concreteInput{}, errors.New("injection_time 不能为空")
	}
	injectionTime, err := parseInjectionTime(*req.InjectionTime)
	if err != nil {
		return concreteInput{}, errors.New("注射时间格式无效")
	}
	if injectionTime.After(now.Add(5 * time.Minute)) {
		return concreteInput{}, errors.New("注射时间不能晚于当前时间")
	}
	if req.InjectionDosage == nil || !finite(*req.InjectionDosage) || *req.InjectionDosage <= 0 || *req.InjectionDosage > 99999999.99 {
		return concreteInput{}, errors.New("注射剂量必须大于0且在有效范围内")
	}
	if req.FactorType == nil || !validFactors[strings.TrimSpace(*req.FactorType)] {
		return concreteInput{}, errors.New("因子类型不正确")
	}
	if req.InjectionSite == nil || !validTreatments[strings.TrimSpace(*req.InjectionSite)] {
		return concreteInput{}, errors.New("治疗类型不正确")
	}
	input := concreteInput{PatientID: *req.PatientID, InjectionTime: injectionTime,
		InjectionDosage: *req.InjectionDosage, FactorType: strings.TrimSpace(*req.FactorType),
		InjectionSite: strings.TrimSpace(*req.InjectionSite), BleedingSite: cleanOptional(req.BleedingSite),
		BleedingSide: cleanOptional(req.BleedingSide), Notes: cleanOptional(req.Notes)}
	if err := validateBleeding(input.InjectionSite, input.BleedingSite, input.BleedingSide); err != nil {
		return concreteInput{}, err
	}
	if input.Notes != nil && len([]rune(*input.Notes)) > 2000 {
		return concreteInput{}, errors.New("备注不能超过2000个字符")
	}
	return input, nil
}

func mergedInput(existing Record, req recordRequest, now time.Time) (concreteInput, error) {
	patientID := existing.PatientID
	injectionTime := existing.InjectionTime
	dosage := existing.InjectionDosage
	factor := existing.FactorType
	treatment := existing.InjectionSite
	bleedingSite := existing.BleedingSite
	bleedingSide := existing.BleedingSide
	notes := existing.Notes
	if req.PatientID != nil {
		patientID = *req.PatientID
	}
	if req.InjectionTime != nil {
		injectionTime = *req.InjectionTime
	}
	if req.InjectionDosage != nil {
		dosage = *req.InjectionDosage
	}
	if req.FactorType != nil {
		factor = *req.FactorType
	}
	if req.InjectionSite != nil {
		treatment = *req.InjectionSite
	}
	if req.BleedingSite != nil {
		bleedingSite = req.BleedingSite
	}
	if req.BleedingSide != nil {
		bleedingSide = req.BleedingSide
	}
	if req.Notes != nil {
		notes = req.Notes
	}
	return requestToConcrete(recordRequest{PatientID: &patientID, InjectionTime: &injectionTime,
		InjectionDosage: &dosage, FactorType: &factor, InjectionSite: &treatment,
		BleedingSite: bleedingSite, BleedingSide: bleedingSide, Notes: notes}, now)
}

func validateBleeding(treatment string, site, side *string) error {
	if treatment != "出血后治疗" {
		if site != nil || side != nil {
			return errors.New("非出血后治疗不能填写出血部位")
		}
		return nil
	}
	// The legacy page allows a user to record a bleeding-treatment injection
	// before selecting the optional location/side. Validate each value when it
	// is supplied while retaining that compatibility.
	if site != nil && !validBleedingSites[*site] {
		return errors.New("出血部位不正确")
	}
	if side != nil && !validBleedingSides[*side] {
		return errors.New("出血侧不正确")
	}
	return nil
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst, maxJSONBody); err != nil {
		// DecodeJSON owns the error response (including 413/415 distinctions).
		// Do not write a second header here.
		return false
	}
	return true
}

func (h *Handler) writeDBError(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, errPatientNotFound) {
		jsonError(w, http.StatusNotFound, "患者不存在")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "记录不存在")
		return
	}
	jsonError(w, http.StatusInternalServerError, message)
}

func jsonError(w http.ResponseWriter, status int, message string) {
	httpx.JSON(w, status, false, message, nil)
}

func htmlError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.Error(w, message, status)
}

func role(principal auth.Principal) string {
	return strings.ToLower(strings.TrimSpace(principal.Role))
}

func recordIDFromRequest(r *http.Request, req recordRequest) (int64, error) {
	if raw := r.URL.Query().Get("id"); raw != "" {
		return strconv.ParseInt(raw, 10, 64)
	}
	if raw := r.URL.Query().Get("record_id"); raw != "" {
		return strconv.ParseInt(raw, 10, 64)
	}
	if req.RecordID == nil || *req.RecordID <= 0 {
		return 0, errors.New("record id missing")
	}
	return *req.RecordID, nil
}

func requiredQueryInt64(r *http.Request, names ...string) (int64, error) {
	for _, name := range names {
		if raw := strings.TrimSpace(r.URL.Query().Get(name)); raw != "" {
			return strconv.ParseInt(raw, 10, 64)
		}
	}
	return 0, errors.New("missing query value")
}

func optionalInt64(raw string) (*int64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return nil, errors.New("invalid id")
	}
	return &value, nil
}

func pageValues(r *http.Request) (int, int, error) {
	page, pageSize := 1, 20
	var err error
	if raw := r.URL.Query().Get("page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 {
			return 0, 0, errors.New("页码无效")
		}
	}
	if raw := r.URL.Query().Get("pageSize"); raw != "" {
		pageSize, err = strconv.Atoi(raw)
		if err != nil || pageSize < 1 || pageSize > maxPageSize {
			return 0, 0, errors.New("每页数量无效")
		}
	}
	return page, pageSize, nil
}

func managementFilters(r *http.Request) (string, []any, error) {
	where := "WHERE 1=1"
	args := make([]any, 0, 4)
	var fromDate time.Time
	var hasFrom bool
	if name := strings.TrimSpace(r.URL.Query().Get("patientName")); name != "" {
		where += " AND p.name LIKE ?"
		args = append(args, "%"+name+"%")
	}
	if factor := strings.TrimSpace(r.URL.Query().Get("factorType")); factor != "" {
		if !validFactors[factor] {
			return "", nil, errors.New("因子类型不正确")
		}
		where += " AND ir.factor_type = ?"
		args = append(args, factor)
	}
	if from := strings.TrimSpace(r.URL.Query().Get("dateFrom")); from != "" {
		parsed, valid := parseDate(from)
		if !valid {
			return "", nil, errors.New("起始日期格式无效")
		}
		fromDate, hasFrom = parsed, true
		where += " AND ir.injection_time >= ?"
		args = append(args, from+" 00:00:00")
	}
	if to := strings.TrimSpace(r.URL.Query().Get("dateTo")); to != "" {
		parsed, valid := parseDate(to)
		if !valid {
			return "", nil, errors.New("结束日期格式无效")
		}
		toDate := parsed
		if hasFrom && toDate.Before(fromDate) {
			return "", nil, errors.New("日期范围无效")
		}
		where += " AND ir.injection_time <= ?"
		args = append(args, to+" 23:59:59")
	}
	return where, args, nil
}

func parseDate(value string) (time.Time, bool) {
	parsed, err := time.Parse("2006-01-02", value)
	return parsed, err == nil
}

func cleanOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func parseInjectionTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("empty time")
	}
	formats := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02T15:04"}
	for _, format := range formats {
		var parsed time.Time
		var err error
		if strings.Contains(format, "Z07") {
			parsed, err = time.Parse(format, value)
		} else {
			parsed, err = time.ParseInLocation(format, value, apptime.Location())
		}
		if err == nil {
			if parsed.Year() < 2000 {
				return time.Time{}, errors.New("time is too old")
			}
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("invalid time")
}

func parseDBTime(value any) (time.Time, error) {
	switch typed := value.(type) {
	case time.Time:
		return typed, nil
	case []byte:
		return parseDBTime(string(typed))
	case string:
		for _, format := range []string{"2006-01-02 15:04:05", time.RFC3339Nano, time.RFC3339} {
			if parsed, err := time.ParseInLocation(format, typed, apptime.Location()); err == nil {
				return parsed, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("unsupported database time %T", value)
}

func formatDBValue(value any) string {
	if value == nil {
		return ""
	}
	if parsed, err := parseDBTime(value); err == nil {
		return parsed.Format("2006-01-02 15:04:05")
	}
	if bytes, ok := value.([]byte); ok {
		return string(bytes)
	}
	return fmt.Sprint(value)
}

func number(value any) float64 {
	switch typed := value.(type) {
	case nil:
		return 0
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case []byte:
		parsed, _ := strconv.ParseFloat(string(typed), 64)
		return parsed
	case string:
		parsed, _ := strconv.ParseFloat(typed, 64)
		return parsed
	default:
		parsed, _ := strconv.ParseFloat(fmt.Sprint(value), 64)
		return parsed
	}
}
