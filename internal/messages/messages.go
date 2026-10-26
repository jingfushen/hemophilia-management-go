// Package messages contains the patient/doctor message APIs.
//
// The package intentionally keeps the SQL close to the handlers.  The old
// PHP implementation exposed the same endpoints from several document-root
// locations, so Register installs both the /api routes and the Chinese
// module aliases used by the existing pages.
package messages

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/httpx"
)

const (
	messageTable = "patient_messages"

	rolePatient = "patient"
	roleDoctor  = "doctor"
)

var mobilePattern = regexp.MustCompile(`^1[3-9][0-9]{9}$`)

// errInactiveDoctor is deliberately kept separate from authentication
// failures.  A signed token proves that the caller was issued a doctor token
// at some point, but the doctors table is the current source of truth for
// whether that account may access or mutate messages.
var errInactiveDoctor = errors.New("doctor account is missing or inactive")

var validDepartments = map[string]struct{}{
	"血液内科":     {},
	"关节与运动医学科": {},
	"康复科":      {},
	"普通外科":     {},
	"牙科":       {},
	"心理与精神科":   {},
	"神经内科或外科":  {},
}

// Register exposes the message API under the canonical and legacy paths.
// A nil database or token manager is accepted at registration time so that
// callers can construct a complete mux before wiring dependencies; requests
// fail with a stable server response until dependencies are available.
func Register(mux *http.ServeMux, db *sql.DB, tokens *auth.TokenManager) {
	if mux == nil {
		return
	}
	h := &handler{db: db, tokens: tokens}

	// Root aliases are used by the copied PHP front end's ../api proxies.
	registerAliases(mux, h.submit, "submit_message")
	registerAliases(mux, h.patientList, "get_patient_messages")
	registerAliases(mux, h.retract, "retract_message")
	registerAliases(mux, h.doctorList, "get_messages")
	registerAliases(mux, h.reply, "reply_message")

	// Keep paths relative to the two module document roots working as well.
	registerModuleAliases(mux, h.submit, "患者留言", "submit_message")
	registerModuleAliases(mux, h.patientList, "患者留言", "get_patient_messages")
	registerModuleAliases(mux, h.retract, "患者留言", "retract_message")
	registerModuleAliases(mux, h.doctorList, "医生查看留言", "get_messages")
	registerModuleAliases(mux, h.reply, "医生查看留言", "reply_message")
}

func registerAliases(mux *http.ServeMux, h http.HandlerFunc, name string) {
	mux.HandleFunc("/api/"+name, h)
	mux.HandleFunc("/api/"+name+".php", h)
}

func registerModuleAliases(mux *http.ServeMux, h http.HandlerFunc, module, name string) {
	base := "/" + module + "/api/" + name
	mux.HandleFunc(base, h)
	mux.HandleFunc(base+".php", h)
}

type handler struct {
	db     *sql.DB
	tokens *auth.TokenManager
}

func writeResponse(w http.ResponseWriter, status int, ok bool, message string, data any) {
	// Keep all feature responses on the shared transport helper.  Apart from
	// setting the content type this makes the CORS/JSON behaviour consistent
	// with the other Go modules.
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	httpx.JSON(w, status, ok, message, data)
}

func writeMethodError(w http.ResponseWriter, expected string) {
	w.Header().Set("Allow", expected)
	writeResponse(w, http.StatusMethodNotAllowed, false, "请求方法不允许", nil)
}

func writeOptions(w http.ResponseWriter, methods string) {
	w.Header().Set("Access-Control-Allow-Methods", methods+", OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) dependencyError(w http.ResponseWriter) bool {
	if h.db == nil {
		writeResponse(w, http.StatusInternalServerError, false, "服务未配置", nil)
		return true
	}
	return false
}

func (h *handler) submit(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeOptions(w, http.MethodPost)
		return
	}
	if r.Method != http.MethodPost {
		writeMethodError(w, http.MethodPost)
		return
	}
	// A submission without patient_id is deliberately public for the visitor
	// form.  The presence of patient_id, including zero/null in malformed
	// requests, makes this an authenticated patient operation.
	body, err := decodeObject(r)
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "请求参数格式不正确", nil)
		return
	}
	patientID, hasPatientID, err := optionalID(body, "patient_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "患者ID不正确", nil)
		return
	}
	if hasPatientID {
		if h.tokens == nil {
			writeResponse(w, http.StatusInternalServerError, false, "服务未配置", nil)
			return
		}
		principal, authErr := h.tokens.Authenticate(r)
		if authErr != nil {
			writeResponse(w, http.StatusUnauthorized, false, "未登录或登录已过期", nil)
			return
		}
		if principal.Role != rolePatient {
			writeResponse(w, http.StatusForbidden, false, "仅患者可以提交关联留言", nil)
			return
		}
		if principal.UserID != patientID {
			writeResponse(w, http.StatusForbidden, false, "患者身份不匹配", nil)
			return
		}
	}

	input, err := parseSubmitInput(body, patientID, hasPatientID)
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, err.Error(), nil)
		return
	}
	if h.dependencyError(w) {
		return
	}

	const query = `
INSERT INTO patient_messages
 (patient_id, patient_name, phone, age, province, city, antibody,
  department, medical_insurance_type, content, images, dicom_batch_id, status, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', NOW())`
	result, err := h.db.Exec(query, nullablePatientID(input.PatientID), input.PatientName,
		input.Phone, input.Age, input.Province, input.City, input.Antibody,
		input.Department, input.MedicalInsuranceType, input.Content, input.Images,
		input.DICOMBatchID)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "提交失败，请稍后重试", nil)
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "提交失败，请稍后重试", nil)
		return
	}
	writeResponse(w, http.StatusOK, true, "留言提交成功，医生会尽快回复", map[string]any{"message_id": id})
}

func (h *handler) patientList(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeOptions(w, http.MethodGet)
		return
	}
	if r.Method != http.MethodGet {
		writeMethodError(w, http.MethodGet)
		return
	}
	patientID, err := queryID(r, "patient_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "患者ID不能为空", nil)
		return
	}
	principal, err := h.authenticate(r, rolePatient)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	if principal.UserID != patientID {
		writeResponse(w, http.StatusForbidden, false, "患者身份不匹配", nil)
		return
	}
	if h.dependencyError(w) {
		return
	}

	const query = `
SELECT pm.id, pm.patient_id, pm.patient_name, pm.phone, pm.age, pm.province,
 pm.city, pm.antibody, pm.department, pm.medical_insurance_type, pm.content,
 pm.images, pm.dicom_batch_id, pm.status, pm.created_at, pm.updated_at,
 dr.id, dr.reply_content, dr.created_at, d.name, d.hospital
FROM patient_messages pm
LEFT JOIN doctor_replies dr ON pm.id = dr.message_id
LEFT JOIN doctors d ON dr.doctor_id = d.id
WHERE pm.patient_id = ?
ORDER BY pm.created_at DESC`
	rows, err := h.db.Query(query, patientID)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}
	defer rows.Close()
	// The legacy PHP patient endpoint includes the doctor reply in each
	// message, and the Flutter patient UI renders it. Do not drop it here.
	items, err := scanMessages(rows, true)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}
	writeResponse(w, http.StatusOK, true, "获取成功", items)
}

func (h *handler) retract(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeOptions(w, http.MethodPost)
		return
	}
	if r.Method != http.MethodPost {
		writeMethodError(w, http.MethodPost)
		return
	}
	body, err := decodeObject(r)
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "请求参数格式不正确", nil)
		return
	}
	messageID, err := requiredID(body, "message_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "留言ID不能为空", nil)
		return
	}
	patientID, err := requiredID(body, "patient_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "患者ID不能为空", nil)
		return
	}
	principal, err := h.authenticate(r, rolePatient)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	if principal.UserID != patientID {
		writeResponse(w, http.StatusForbidden, false, "患者身份不匹配", nil)
		return
	}
	if h.dependencyError(w) {
		return
	}

	// Marking the row withdrawn retains the audit trail and is safe if a
	// future reply was concurrently created.  The status predicate makes the
	// transition atomic and prevents retracting a replied message.
	const query = `UPDATE patient_messages
SET status = 'withdrawn', updated_at = NOW()
WHERE id = ? AND patient_id = ? AND status = 'pending'`
	result, err := h.db.Exec(query, messageID, patientID)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "撤回失败，请稍后重试", nil)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "撤回失败，请稍后重试", nil)
		return
	}
	if count == 0 {
		writeResponse(w, http.StatusConflict, false, "留言不存在或只有待回复的留言可以撤回", nil)
		return
	}
	writeResponse(w, http.StatusOK, true, "撤回成功", nil)
}

func (h *handler) doctorList(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeOptions(w, http.MethodGet)
		return
	}
	if r.Method != http.MethodGet {
		writeMethodError(w, http.MethodGet)
		return
	}
	principal, err := h.authenticate(r, roleDoctor)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	if h.dependencyError(w) {
		return
	}
	if err := h.requireActiveDoctor(principal.UserID); err != nil {
		h.writeDoctorStatusError(w, err, "获取失败，请稍后重试")
		return
	}

	department := strings.TrimSpace(r.URL.Query().Get("department"))
	if department == "" {
		department = "all"
	}
	antibody := strings.TrimSpace(r.URL.Query().Get("antibody"))
	if antibody == "" {
		antibody = "all"
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "all"
	}
	if err := validateFilters(department, antibody, status); err != nil {
		writeResponse(w, http.StatusBadRequest, false, err.Error(), nil)
		return
	}
	page, limit := parsePagination(r)
	where, args := messageFilters(department, antibody, status)

	countQuery := "SELECT COUNT(*) FROM patient_messages pm" + where
	var total int
	if err := h.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}

	var statistics struct {
		Total, Pending, Replied, TodayNew int
	}
	const statisticsQuery = `SELECT
 COUNT(*),
 COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0),
 COALESCE(SUM(CASE WHEN status = 'replied' THEN 1 ELSE 0 END), 0),
 COALESCE(SUM(CASE WHEN DATE(created_at) = CURDATE() THEN 1 ELSE 0 END), 0)
FROM patient_messages`
	if err := h.db.QueryRow(statisticsQuery).Scan(&statistics.Total, &statistics.Pending,
		&statistics.Replied, &statistics.TodayNew); err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}

	query := `SELECT pm.id, pm.patient_id, pm.patient_name, pm.phone, pm.age,
 pm.province, pm.city, pm.antibody, pm.department, pm.medical_insurance_type,
 pm.content, pm.images, pm.dicom_batch_id, pm.status, pm.created_at, pm.updated_at,
 dr.id, dr.reply_content, dr.created_at, d.name, d.hospital
FROM patient_messages pm
LEFT JOIN doctor_replies dr ON pm.id = dr.message_id
LEFT JOIN doctors d ON dr.doctor_id = d.id` + where +
		" ORDER BY pm.created_at DESC LIMIT ? OFFSET ?"
	args = append(args, limit, (page-1)*limit)
	rows, err := h.db.Query(query, args...)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}
	defer rows.Close()
	items, err := scanMessages(rows, true)
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "获取失败，请稍后重试", nil)
		return
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	data := map[string]any{
		"messages": items,
		"pagination": map[string]any{
			"page": page, "limit": limit, "total": total, "total_pages": totalPages,
		},
		"statistics": map[string]any{
			"total": statistics.Total, "pending": statistics.Pending,
			"replied": statistics.Replied, "today_new": statistics.TodayNew,
		},
	}
	writeResponse(w, http.StatusOK, true, "获取成功", data)
}

func (h *handler) reply(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeOptions(w, http.MethodPost)
		return
	}
	if r.Method != http.MethodPost {
		writeMethodError(w, http.MethodPost)
		return
	}
	body, err := decodeObject(r)
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "请求参数格式不正确", nil)
		return
	}
	messageID, err := requiredID(body, "message_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "留言ID不能为空", nil)
		return
	}
	doctorID, err := requiredID(body, "doctor_id")
	if err != nil {
		writeResponse(w, http.StatusBadRequest, false, "医生ID不能为空", nil)
		return
	}
	replyContent, ok := stringField(body, "reply_content")
	if !ok || strings.TrimSpace(replyContent) == "" {
		writeResponse(w, http.StatusBadRequest, false, "回复内容不能为空", nil)
		return
	}
	if len([]rune(strings.TrimSpace(replyContent))) > 10000 {
		writeResponse(w, http.StatusBadRequest, false, "回复内容过长", nil)
		return
	}
	principal, err := h.authenticate(r, roleDoctor)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}
	if principal.UserID != doctorID {
		writeResponse(w, http.StatusForbidden, false, "医生身份不匹配", nil)
		return
	}
	if h.dependencyError(w) {
		return
	}
	if err := h.requireActiveDoctor(principal.UserID); err != nil {
		h.writeDoctorStatusError(w, err, "回复失败，请稍后重试")
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	defer func() { _ = tx.Rollback() }()

	// Tokens remain valid until expiry, but an administrator can disable or
	// remove a doctor in the meantime.  Re-check the account inside the same
	// transaction as the reply so stale doctor tokens cannot write replies.
	var activeDoctorID int64
	if err := tx.QueryRow("SELECT id FROM doctors WHERE id = ? AND status = 1", doctorID).Scan(&activeDoctorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeResponse(w, http.StatusForbidden, false, "医生账号不存在或已停用", nil)
			return
		}
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}

	var currentStatus string
	if err := tx.QueryRow("SELECT status FROM patient_messages WHERE id = ? FOR UPDATE", messageID).Scan(&currentStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeResponse(w, http.StatusNotFound, false, "留言不存在", nil)
			return
		}
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	if currentStatus == "replied" {
		writeResponse(w, http.StatusConflict, false, "该留言已回复", nil)
		return
	}
	if currentStatus == "withdrawn" {
		writeResponse(w, http.StatusConflict, false, "已撤回的留言不能回复", nil)
		return
	}

	result, err := tx.Exec(`INSERT INTO doctor_replies
 (message_id, doctor_id, reply_content, created_at)
VALUES (?, ?, ?, NOW())`, messageID, doctorID, strings.TrimSpace(replyContent))
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	replyID, err := result.LastInsertId()
	if err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	if _, err := tx.Exec(`UPDATE patient_messages
SET status = 'replied', updated_at = NOW()
WHERE id = ? AND status = 'pending'`, messageID); err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	if err := tx.Commit(); err != nil {
		writeResponse(w, http.StatusInternalServerError, false, "回复失败，请稍后重试", nil)
		return
	}
	writeResponse(w, http.StatusOK, true, "回复成功", map[string]any{"reply_id": replyID})
}

func (h *handler) authenticate(r *http.Request, role string) (auth.Principal, error) {
	if h.tokens == nil {
		return auth.Principal{}, errors.New("auth not configured")
	}
	principal, err := h.tokens.Authenticate(r)
	if err != nil {
		return auth.Principal{}, err
	}
	if principal.UserID <= 0 || principal.Role != role {
		return auth.Principal{}, fmt.Errorf("forbidden")
	}
	return principal, nil
}

// requireActiveDoctor checks the current database status on every doctor
// message request.  Token validity alone is intentionally insufficient: an
// administrator may have disabled or removed a doctor after the token was
// issued.  reply repeats this check inside its transaction to close the
// disable-between-check-and-write race.
func (h *handler) requireActiveDoctor(userID int64) error {
	var activeDoctorID int64
	err := h.db.QueryRow(
		"SELECT id FROM doctors WHERE id = ? AND status = 1", userID,
	).Scan(&activeDoctorID)
	if errors.Is(err, sql.ErrNoRows) {
		return errInactiveDoctor
	}
	if err != nil {
		return fmt.Errorf("check active doctor: %w", err)
	}
	return nil
}

func (h *handler) writeDoctorStatusError(w http.ResponseWriter, err error, failureMessage string) {
	if errors.Is(err, errInactiveDoctor) {
		writeResponse(w, http.StatusForbidden, false, "医生账号不存在或已停用", nil)
		return
	}
	writeResponse(w, http.StatusInternalServerError, false, failureMessage, nil)
}

func (h *handler) writeAuthError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	if strings.Contains(strings.ToLower(err.Error()), "forbidden") {
		writeResponse(w, http.StatusForbidden, false, "权限不足", nil)
		return
	}
	writeResponse(w, http.StatusUnauthorized, false, "未登录或登录已过期", nil)
}

type submitInput struct {
	PatientID            int64
	PatientName          string
	Phone                string
	Age                  int
	Province             string
	City                 string
	Antibody             string
	Department           string
	MedicalInsuranceType string
	Content              string
	Images               any
	DICOMBatchID         any
}

func parseSubmitInput(body map[string]json.RawMessage, patientID int64, hasPatientID bool) (submitInput, error) {
	var input submitInput
	input.PatientID = patientID
	if !hasPatientID {
		input.PatientID = 0
	}
	fields := []struct {
		key   string
		dest  *string
		label string
	}{
		{"patient_name", &input.PatientName, "患者姓名"},
		{"phone", &input.Phone, "联系电话"},
		{"province", &input.Province, "省份"},
		{"city", &input.City, "城市"},
		{"antibody", &input.Antibody, "抗体情况"},
		{"department", &input.Department, "咨询科室"},
		{"medical_insurance_type", &input.MedicalInsuranceType, "医保类型"},
		{"content", &input.Content, "留言内容"},
	}
	for _, field := range fields {
		value, ok := stringField(body, field.key)
		if !ok || strings.TrimSpace(value) == "" {
			return submitInput{}, fmt.Errorf("%s不能为空", field.label)
		}
		*field.dest = strings.TrimSpace(value)
	}
	if !mobilePattern.MatchString(input.Phone) {
		return submitInput{}, errors.New("手机号格式不正确")
	}
	if raw, ok := body["age"]; !ok {
		return submitInput{}, errors.New("年龄不能为空")
	} else if age, err := integerRaw(raw); err != nil || age < 0 || age > 120 {
		return submitInput{}, errors.New("年龄必须在0-120之间")
	} else {
		input.Age = int(age)
	}
	if input.Antibody != "yes" && input.Antibody != "no" {
		return submitInput{}, errors.New("抗体参数不正确")
	}
	if _, ok := validDepartments[input.Department]; !ok {
		return submitInput{}, errors.New("科室参数不正确")
	}
	if len([]rune(input.PatientName)) > 50 || len([]rune(input.Province)) > 50 || len([]rune(input.City)) > 50 ||
		len([]rune(input.MedicalInsuranceType)) > 50 || len([]rune(input.Content)) > 100000 {
		return submitInput{}, errors.New("留言参数过长")
	}

	images, err := parseImages(body["images"])
	if err != nil {
		return submitInput{}, err
	}
	input.Images = images
	if raw, ok := body["dicom_batch_id"]; ok {
		value, ok := stringRaw(raw)
		if !ok {
			return submitInput{}, errors.New("DICOM批次ID不正确")
		}
		value = strings.TrimSpace(value)
		if len(value) > 64 {
			return submitInput{}, errors.New("DICOM批次ID过长")
		}
		if value != "" {
			input.DICOMBatchID = value
		}
	}
	return input, nil
}

func parseImages(raw json.RawMessage) (any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	// Form submissions carry the JSON array as a string.  Accept that legacy
	// representation while still requiring the decoded value to be an array.
	if len(raw) > 0 && raw[0] == '"' {
		var encoded string
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return nil, errors.New("图片参数不正确")
		}
		raw = json.RawMessage(encoded)
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, errors.New("图片参数不正确")
	}
	if len(values) > 20 {
		return nil, errors.New("图片数量不能超过20张")
	}
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
		if len(values[i]) > 2048 {
			return nil, errors.New("图片地址过长")
		}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, errors.New("图片参数不正确")
	}
	return string(encoded), nil
}

func validateFilters(department, antibody, status string) error {
	if department != "all" {
		if _, ok := validDepartments[department]; !ok {
			return errors.New("科室参数不正确")
		}
	}
	if antibody != "all" && antibody != "yes" && antibody != "no" {
		return errors.New("抗体参数不正确")
	}
	if status != "all" && status != "pending" && status != "replied" && status != "withdrawn" {
		return errors.New("状态参数不正确")
	}
	return nil
}

func messageFilters(department, antibody, status string) (string, []any) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if department != "all" {
		conditions = append(conditions, "pm.department = ?")
		args = append(args, department)
	}
	if antibody != "all" {
		conditions = append(conditions, "pm.antibody = ?")
		args = append(args, antibody)
	}
	if status != "all" {
		conditions = append(conditions, "pm.status = ?")
		args = append(args, status)
	}
	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func parsePagination(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

type messageItem struct {
	ID                   int64      `json:"id"`
	PatientID            *int64     `json:"patient_id"`
	PatientName          string     `json:"patient_name"`
	Phone                string     `json:"phone"`
	Age                  int        `json:"age"`
	Province             string     `json:"province"`
	City                 string     `json:"city"`
	Antibody             string     `json:"antibody"`
	Department           string     `json:"department"`
	MedicalInsuranceType string     `json:"medical_insurance_type"`
	Content              string     `json:"content"`
	Images               []string   `json:"images"`
	DICOMBatchID         *string    `json:"dicom_batch_id"`
	Status               string     `json:"status"`
	CreatedAt            string     `json:"created_at"`
	UpdatedAt            string     `json:"updated_at"`
	Reply                *replyItem `json:"reply,omitempty"`
}

type replyItem struct {
	ID             int64  `json:"id"`
	Content        string `json:"content"`
	DoctorName     string `json:"doctor_name"`
	DoctorHospital string `json:"doctor_hospital"`
	CreatedAt      string `json:"created_at"`
}

type rowScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanMessages(rows rowScanner, includeReplies bool) ([]messageItem, error) {
	items := make([]messageItem, 0)
	for rows.Next() {
		var item messageItem
		var patientID sql.NullInt64
		var patientName, status sql.NullString
		var imagesRaw any
		var batchID sql.NullString
		var replyID sql.NullInt64
		var replyContent sql.NullString
		var createdAt, updatedAt, replyCreated timestamp
		var doctorName sql.NullString
		var doctorHospital sql.NullString
		if err := rows.Scan(&item.ID, &patientID, &patientName, &item.Phone, &item.Age,
			&item.Province, &item.City, &item.Antibody, &item.Department,
			&item.MedicalInsuranceType, &item.Content, &imagesRaw, &batchID,
			&status, &createdAt, &updatedAt, &replyID, &replyContent,
			&replyCreated, &doctorName, &doctorHospital); err != nil {
			return nil, err
		}
		item.PatientName = patientName.String
		item.Status = status.String
		item.CreatedAt = createdAt.String
		item.UpdatedAt = updatedAt.String
		if patientID.Valid {
			value := patientID.Int64
			item.PatientID = &value
		}
		if batchID.Valid {
			value := batchID.String
			item.DICOMBatchID = &value
		}
		item.Images = decodeImagesValue(imagesRaw)
		if includeReplies && replyID.Valid {
			item.Reply = &replyItem{ID: replyID.Int64, Content: replyContent.String,
				DoctorName: doctorName.String, DoctorHospital: doctorHospital.String,
				CreatedAt: replyCreated.String}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// timestamp normalizes the two forms returned by MySQL drivers (time.Time
// when parseTime=true and []byte/string otherwise) to the legacy API's
// "YYYY-MM-DD HH:MM:SS" representation.
type timestamp struct {
	String string
}

func (value *timestamp) Scan(src any) error {
	switch typed := src.(type) {
	case nil:
		value.String = ""
	case time.Time:
		value.String = typed.Format("2006-01-02 15:04:05")
	case []byte:
		value.String = string(typed)
	case string:
		value.String = typed
	default:
		return fmt.Errorf("messages: unsupported timestamp type %T", src)
	}
	return nil
}

func decodeImagesValue(value any) []string {
	if value == nil {
		return []string{}
	}
	var raw []byte
	switch typed := value.(type) {
	case []byte:
		raw = typed
	case string:
		raw = []byte(typed)
	default:
		return []string{}
	}
	var images []string
	if json.Unmarshal(raw, &images) != nil || images == nil {
		return []string{}
	}
	return images
}

func decodeObject(r *http.Request) (map[string]json.RawMessage, error) {
	if r.Body == nil {
		return nil, io.EOF
	}
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "application/json") {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		body := make(map[string]json.RawMessage, len(r.Form))
		for key, values := range r.Form {
			if len(values) == 0 {
				continue
			}
			encoded, err := json.Marshal(values[0])
			if err != nil {
				return nil, err
			}
			body[key] = encoded
		}
		return body, nil
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	var body map[string]json.RawMessage
	if err := decoder.Decode(&body); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errors.New("object required")
	}
	return body, nil
}

func requiredID(body map[string]json.RawMessage, field string) (int64, error) {
	raw, ok := body[field]
	if !ok {
		return 0, errors.New("missing")
	}
	value, err := integerRaw(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid")
	}
	return value, nil
}

func optionalID(body map[string]json.RawMessage, field string) (int64, bool, error) {
	raw, ok := body[field]
	if !ok {
		return 0, false, nil
	}
	value, err := integerRaw(raw)
	if err != nil || value <= 0 {
		return 0, true, errors.New("invalid")
	}
	return value, true, nil
}

func queryID(r *http.Request, field string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(field)), 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid")
	}
	return value, nil
}

func integerRaw(raw json.RawMessage) (int64, error) {
	var number json.Number
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		var text string
		if stringErr := json.Unmarshal(raw, &text); stringErr != nil {
			return 0, err
		}
		return strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	}
	value, err := strconv.ParseInt(string(number), 10, 64)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func stringField(body map[string]json.RawMessage, field string) (string, bool) {
	raw, ok := body[field]
	if !ok {
		return "", false
	}
	return stringRaw(raw)
}

func stringRaw(raw json.RawMessage) (string, bool) {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}

func nullablePatientID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}
