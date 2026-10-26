// Package admin implements the administrator dashboard and the patient
// management endpoint used by the doctor dashboard.
//
// The package deliberately registers the legacy PHP-shaped paths.  Keeping
// the paths and the success/data/message envelope stable lets the existing
// HTML clients migrate independently of the Go service.
package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/httpx"

	"golang.org/x/crypto/bcrypt"
)

const (
	maxJSONBody      = 1 << 20
	defaultPage      = 1
	defaultPageSize  = 20
	maxPageSize      = 100
	maxAdminAttempts = 5
	adminLockout     = 15 * time.Minute

	roleAdmin       = "admin"
	roleDoctor      = "doctor"
	phoneExpression = `^1[3-9][0-9]{9}$`
)

var phonePattern = regexp.MustCompile(phoneExpression)

// Handler owns the dependencies shared by all admin routes.
type Handler struct {
	db     *sql.DB
	tokens *auth.TokenManager
}

// Register installs all legacy administrator and doctor-patient routes on
// mux.  No public administrator-initialisation endpoint is registered.
func Register(mux *http.ServeMux, db *sql.DB, tokens *auth.TokenManager) {
	if mux == nil {
		return
	}
	h := &Handler{db: db, tokens: tokens}

	mux.Handle("/管理员/api/admin.php", http.HandlerFunc(h.admin))
	mux.Handle("/管理员/api/patients.php", http.HandlerFunc(h.adminPatients))
	mux.Handle("/管理员/api/doctors.php", http.HandlerFunc(h.doctors))
	mux.Handle("/管理员/api/messages.php", http.HandlerFunc(h.messages))
	mux.Handle("/管理员/api/logs.php", http.HandlerFunc(h.logs))
	mux.Handle("/医生管理系统/api/patients.php", http.HandlerFunc(h.doctorPatients))
}

func (h *Handler) admin(w http.ResponseWriter, r *http.Request) {
	if r == nil {
		writeError(w, http.StatusBadRequest, "请求无效")
		return
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	action := r.URL.Query().Get("action")
	if action == "login" {
		if !requireMethod(w, r, http.MethodPost) {
			return
		}
		h.adminLogin(w, r)
		return
	}
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if _, ok := h.requireRoles(w, r, roleAdmin); !ok {
		return
	}

	switch action {
	case "stats":
		h.adminStats(w, r)
	case "recent-activity":
		h.recentActivity(w, r)
	default:
		writeError(w, http.StatusBadRequest, "未知操作")
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) adminLogin(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" || in.Password == "" {
		writeError(w, http.StatusBadRequest, "账号和密码不能为空")
		return
	}
	if len(in.Username) > 50 || len(in.Password) > 72 {
		writeError(w, http.StatusBadRequest, "账号或密码格式不正确")
		return
	}
	if h.db == nil || h.tokens == nil {
		writeError(w, http.StatusInternalServerError, "服务未配置完整")
		return
	}
	// Use a stable, normalized account identifier so failed attempts are
	// rate-limited before looking up the account.  Keeping the check before the
	// account query makes both unknown and known usernames take the same path.
	identifier := "admin:" + strings.ToLower(in.Username)
	rate, err := h.adminLoginRate(r.Context(), identifier)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	if rate.locked() {
		writeError(w, http.StatusTooManyRequests, "登录失败次数过多，请稍后再试")
		return
	}

	var (
		id       int64
		username string
		name     string
		role     string
		hash     string
	)
	err = h.db.QueryRowContext(r.Context(),
		"SELECT id, username, name, role, password FROM admins WHERE username = ?",
		in.Username,
	).Scan(&id, &username, &name, &role, &hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.adminLoginFailure(w, r, identifier, 0, rate, "账号或密码错误")
			return
		}
		writeError(w, http.StatusInternalServerError, "登录失败")
		return
	}
	// Only the database's super_admin role can mint the privileged admin
	// token.  Legacy rows may contain doctor/nurse/unknown values; those rows
	// are deliberately treated as an authentication failure and never become
	// an admin principal, even when the password is correct.
	if !comparePassword(hash, in.Password) || role != "super_admin" {
		h.adminLoginFailure(w, r, identifier, id, rate, "账号或密码错误")
		return
	}
	if err := h.clearAdminLoginFailures(r.Context(), identifier); err != nil {
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}

	token, expiresAt, err := h.tokens.Issue(id, roleAdmin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "登录失败")
		return
	}
	// A successful privileged login is audited.  The dashboard permission is
	// represented by the stable "admin" token role, while the database role is
	// retained in the response for clients that display the legacy value.
	if _, err := h.db.ExecContext(r.Context(),
		"INSERT INTO login_logs (user_type, user_id, ip_address, user_agent, status) VALUES (?, ?, ?, ?, ?)",
		roleAdmin, id, remoteAddress(r), truncate(r.UserAgent(), 255), "success",
	); err != nil {
		// Do not mint a privileged session when the required audit record could
		// not be persisted.  This keeps the login audit complete and makes an
		// unavailable audit table fail closed.
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}

	data := map[string]any{
		"id":         id,
		"username":   username,
		"name":       name,
		"role":       role,
		"token":      token,
		"expiresAt":  expiresAt,
		"expires_at": expiresAt,
	}
	writeOK(w, http.StatusOK, "登录成功", data)
}

type adminRateStatus struct {
	attempts    int
	lockedUntil time.Time
}

func (s adminRateStatus) locked() bool {
	return s.attempts >= maxAdminAttempts || (!s.lockedUntil.IsZero() && time.Now().Before(s.lockedUntil))
}

func (h *Handler) adminLoginRate(ctx context.Context, identifier string) (adminRateStatus, error) {
	var (
		attempts    int
		lockedValue any
	)
	err := h.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(locked_until)
        FROM login_attempts
        WHERE identifier = ? AND created_at > DATE_SUB(NOW(), INTERVAL 15 MINUTE)`, identifier).Scan(&attempts, &lockedValue)
	if err != nil {
		return adminRateStatus{}, err
	}
	lockedUntil, _ := parseAdminDBTime(lockedValue)
	return adminRateStatus{attempts: attempts, lockedUntil: lockedUntil}, nil
}

func parseAdminDBTime(value any) (time.Time, bool) {
	switch value := value.(type) {
	case time.Time:
		return value, true
	case []byte:
		return parseAdminDBTime(string(value))
	case string:
		for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339Nano, time.RFC3339} {
			if parsed, err := time.ParseInLocation(layout, value, apptime.Location()); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func (h *Handler) adminLoginFailure(w http.ResponseWriter, r *http.Request, identifier string, userID int64, prior adminRateStatus, message string) {
	lockedUntil := any(nil)
	if prior.attempts+1 >= maxAdminAttempts {
		// locked_until is a MySQL DATETIME (without timezone).  Use the local
		// wall clock that the driver also uses when decoding it, rather than
		// serializing UTC into a timezone-less column.
		lockedUntil = time.Now().Add(adminLockout)
	}
	if _, err := h.db.ExecContext(r.Context(),
		"INSERT INTO login_attempts (identifier, ip_address, created_at, locked_until) VALUES (?, ?, NOW(), ?)",
		identifier, remoteAddress(r), lockedUntil,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	// user_id is required by the legacy schema.  Zero intentionally denotes an
	// unknown username; the response remains identical for all failures.
	_, auditErr := h.db.ExecContext(r.Context(),
		"INSERT INTO login_logs (user_type, user_id, ip_address, user_agent, status) VALUES (?, ?, ?, ?, ?)",
		roleAdmin, userID, remoteAddress(r), truncate(r.UserAgent(), 255), "failed",
	)
	if auditErr != nil {
		writeError(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	if prior.attempts+1 >= maxAdminAttempts {
		writeError(w, http.StatusTooManyRequests, "登录失败次数过多，请稍后再试")
		return
	}
	writeError(w, http.StatusUnauthorized, message)
}

func (h *Handler) clearAdminLoginFailures(ctx context.Context, identifier string) error {
	_, err := h.db.ExecContext(ctx, "DELETE FROM login_attempts WHERE identifier = ?", identifier)
	return err
}

func (h *Handler) adminStats(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	var (
		totalPatients  int64
		totalDoctors   int64
		pendingMessage int64
		todayLogins    int64
	)
	queries := []struct {
		sql  string
		args []any
		out  *int64
	}{
		{"SELECT COUNT(*) FROM patients", nil, &totalPatients},
		{"SELECT COUNT(*) FROM doctors WHERE status = ?", []any{1}, &totalDoctors},
		{"SELECT COUNT(*) FROM patient_messages WHERE status = ?", []any{"pending"}, &pendingMessage},
		{"SELECT COUNT(*) FROM login_logs WHERE DATE(login_time) = ?", []any{time.Now().Format("2006-01-02")}, &todayLogins},
	}
	for _, q := range queries {
		if err := h.db.QueryRowContext(r.Context(), q.sql, q.args...).Scan(q.out); err != nil {
			writeError(w, http.StatusInternalServerError, "获取统计数据失败")
			return
		}
	}
	writeOK(w, http.StatusOK, "", map[string]any{
		"totalPatients":   totalPatients,
		"totalDoctors":    totalDoctors,
		"pendingMessages": pendingMessage,
		"todayLogins":     todayLogins,
	})
}

func (h *Handler) recentActivity(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	query := `SELECT ll.login_time AS time,
        CASE
            WHEN ll.user_type = 'patient' THEN (SELECT name FROM patients WHERE id = ll.user_id)
            WHEN ll.user_type = 'doctor' THEN (SELECT name FROM doctors WHERE id = ll.user_id)
            WHEN ll.user_type IN ('admin', 'super_admin') THEN (SELECT name FROM admins WHERE id = ll.user_id)
            ELSE NULL
        END AS user,
        CASE
            WHEN ll.user_type = 'patient' THEN '患者登录'
            WHEN ll.user_type = 'doctor' THEN '医生登录'
            WHEN ll.user_type IN ('admin', 'super_admin') THEN '管理员登录'
            ELSE '系统操作'
        END AS action,
        ll.status
        FROM login_logs ll ORDER BY ll.login_time DESC LIMIT 10`
	rows, err := h.db.QueryContext(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取最近活动失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取最近活动失败")
		return
	}
	writeOK(w, http.StatusOK, "", data)
}

func (h *Handler) adminPatients(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.requireRoles(w, r, roleAdmin); !ok {
		return
	}
	action := r.URL.Query().Get("action")
	switch {
	case r.Method == http.MethodGet && action == "list":
		h.patientList(w, r, false)
	case r.Method == http.MethodGet && action == "detail":
		h.patientDetail(w, r)
	case r.Method == http.MethodPost && action == "create":
		h.patientCreate(w, r)
	case r.Method == http.MethodPost && action == "update":
		h.patientUpdate(w, r)
	case r.Method == http.MethodDelete && (action == "" || action == "delete"):
		h.patientDelete(w, r)
	default:
		methodNotAllowedOrUnknown(w, r, action, "GET, POST, DELETE")
	}
}

func (h *Handler) doctors(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.requireRoles(w, r, roleAdmin); !ok {
		return
	}
	action := r.URL.Query().Get("action")
	switch {
	case r.Method == http.MethodGet && action == "list":
		h.doctorList(w, r)
	case r.Method == http.MethodGet && action == "detail":
		h.doctorDetail(w, r)
	case r.Method == http.MethodPost && action == "create":
		h.doctorCreate(w, r)
	case r.Method == http.MethodPost && action == "update":
		h.doctorUpdate(w, r)
	case r.Method == http.MethodDelete && (action == "" || action == "delete"):
		h.doctorDelete(w, r)
	default:
		methodNotAllowedOrUnknown(w, r, action, "GET, POST, DELETE")
	}
}

type patientInput struct {
	Phone            *string  `json:"phone"`
	Password         *string  `json:"password"`
	Name             *string  `json:"name"`
	Gender           *string  `json:"gender"`
	Age              *int     `json:"age"`
	HemophiliaType   *string  `json:"hemophilia_type"`
	Province         *string  `json:"province"`
	City             *string  `json:"city"`
	Weight           *float64 `json:"weight"`
	BaselineActivity *float64 `json:"baseline_activity"`
	HalfLife         *float64 `json:"half_life"`
	RecoveryRate     *float64 `json:"recovery_rate"`
	Inhibitor        *int     `json:"inhibitor"`
}

var patientColumns = `id, phone, name, gender, age, hemophilia_type, province, city,
    weight, baseline_activity, half_life, recovery_rate, inhibitor, registration_date`

func (h *Handler) patientList(w http.ResponseWriter, r *http.Request, paginated bool) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	q := "SELECT " + patientColumns + " FROM patients WHERE 1=1"
	args := make([]any, 0, 6)
	params := r.URL.Query()
	if search := strings.TrimSpace(params.Get("search")); search != "" {
		q += " AND (name LIKE ? OR phone LIKE ?)"
		like := "%" + search + "%"
		args = append(args, like, like)
	}
	if typ := strings.TrimSpace(params.Get("type")); typ != "" {
		if !validHemophiliaType(typ) {
			writeError(w, http.StatusBadRequest, "血友病类型不正确")
			return
		}
		q += " AND hemophilia_type = ?"
		args = append(args, typ)
	}
	if province := strings.TrimSpace(params.Get("province")); province != "" {
		if utf8.RuneCountInString(province) > 50 {
			writeError(w, http.StatusBadRequest, "省份格式不正确")
			return
		}
		q += " AND province = ?"
		args = append(args, province)
	}
	q += " ORDER BY id DESC"

	page, pageSize := defaultPage, defaultPageSize
	if paginated {
		var err error
		page, pageSize, err = parsePagination(params.Get("page"), firstNonEmpty(params.Get("pageSize"), params.Get("page_size")))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if paginated {
		var total int64
		if err := h.db.QueryRowContext(r.Context(), countPatientsQuery(params), countPatientsArgs(params)...).Scan(&total); err != nil {
			writeError(w, http.StatusInternalServerError, "获取患者列表失败")
			return
		}
		q += " LIMIT ? OFFSET ?"
		args = append(args, pageSize, (page-1)*pageSize)
		rows, err := h.db.QueryContext(r.Context(), q, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "获取患者列表失败")
			return
		}
		data, err := rowsToMaps(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "获取患者列表失败")
			return
		}
		writeOK(w, http.StatusOK, "", map[string]any{"list": data, "total": total, "page": page, "pageSize": pageSize})
		return
	}

	rows, err := h.db.QueryContext(r.Context(), q, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取患者列表失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取患者列表失败")
		return
	}
	writeOK(w, http.StatusOK, "", data)
}

func countPatientsQuery(params map[string][]string) string {
	q := "SELECT COUNT(*) FROM patients WHERE 1=1"
	if strings.TrimSpace(firstValue(params, "search")) != "" {
		q += " AND (name LIKE ? OR phone LIKE ?)"
	}
	if strings.TrimSpace(firstValue(params, "type")) != "" {
		q += " AND hemophilia_type = ?"
	}
	if strings.TrimSpace(firstValue(params, "province")) != "" {
		q += " AND province = ?"
	}
	return q
}

func countPatientsArgs(params map[string][]string) []any {
	args := make([]any, 0, 4)
	if search := strings.TrimSpace(firstValue(params, "search")); search != "" {
		like := "%" + search + "%"
		args = append(args, like, like)
	}
	if typ := strings.TrimSpace(firstValue(params, "type")); typ != "" {
		args = append(args, typ)
	}
	if province := strings.TrimSpace(firstValue(params, "province")); province != "" {
		args = append(args, province)
	}
	return args
}

func (h *Handler) patientDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok || h.db == nil {
		if ok && h.db == nil {
			writeError(w, http.StatusInternalServerError, "数据库未配置")
		}
		return
	}
	rows, err := h.db.QueryContext(r.Context(), "SELECT "+patientColumns+" FROM patients WHERE id = ?", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取患者详情失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取患者详情失败")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusNotFound, "患者不存在")
		return
	}
	writeOK(w, http.StatusOK, "", data[0])
}

func (h *Handler) patientCreate(w http.ResponseWriter, r *http.Request) {
	var in patientInput
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	if err := validatePatientInput(in, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	password := *in.Password
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "患者创建失败")
		return
	}
	res, err := h.db.ExecContext(r.Context(), `INSERT INTO patients
        (phone, password, name, gender, age, hemophilia_type, province, city,
         weight, baseline_activity, half_life, recovery_rate, inhibitor)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		*in.Phone, string(hash), *in.Name, valueOrString(in.Gender, "male"), valueOrInt(in.Age, 0),
		valueOrString(in.HemophiliaType, "A"), valueOrString(in.Province, ""), valueOrString(in.City, ""),
		valueOrFloat(in.Weight, 0), valueOrFloat(in.BaselineActivity, 0), nullableFloat(in.HalfLife),
		nullableFloat(in.RecoveryRate), valueOrInt(in.Inhibitor, 0),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "患者创建失败")
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "患者创建失败")
		return
	}
	writeOK(w, http.StatusOK, "患者创建成功", map[string]any{"id": id})
}

func (h *Handler) patientUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	var in patientInput
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	if err := validatePatientInput(in, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fields, args := patientUpdateFields(in)
	if len(fields) == 0 {
		writeError(w, http.StatusBadRequest, "没有要更新的字段")
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	args = append(args, id)
	res, err := h.db.ExecContext(r.Context(), "UPDATE patients SET "+strings.Join(fields, ", ")+" WHERE id = ?", args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "患者更新失败")
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		writeError(w, http.StatusNotFound, "患者不存在")
		return
	}
	writeOK(w, http.StatusOK, "患者更新成功", nil)
}

func (h *Handler) patientDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	res, err := h.db.ExecContext(r.Context(), "DELETE FROM patients WHERE id = ?", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "患者删除失败")
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		writeError(w, http.StatusNotFound, "患者不存在")
		return
	}
	writeOK(w, http.StatusOK, "患者删除成功", nil)
}

type doctorInput struct {
	Phone      *string `json:"phone"`
	Password   *string `json:"password"`
	Name       *string `json:"name"`
	Hospital   *string `json:"hospital"`
	Department *string `json:"department"`
	Status     *int    `json:"status"`
}

const doctorColumns = `id, phone, name, hospital, department, status, created_at`

func (h *Handler) doctorList(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	q := "SELECT " + doctorColumns + " FROM doctors WHERE 1=1"
	args := make([]any, 0, 3)
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		q += " AND (name LIKE ? OR phone LIKE ?)"
		like := "%" + search + "%"
		args = append(args, like, like)
	}
	if hospital := strings.TrimSpace(r.URL.Query().Get("hospital")); hospital != "" {
		if utf8.RuneCountInString(hospital) > 100 {
			writeError(w, http.StatusBadRequest, "医院格式不正确")
			return
		}
		q += " AND hospital = ?"
		args = append(args, hospital)
	}
	q += " ORDER BY id DESC"
	rows, err := h.db.QueryContext(r.Context(), q, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取医生列表失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取医生列表失败")
		return
	}
	writeOK(w, http.StatusOK, "", data)
}

func (h *Handler) doctorDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok || h.db == nil {
		if ok && h.db == nil {
			writeError(w, http.StatusInternalServerError, "数据库未配置")
		}
		return
	}
	rows, err := h.db.QueryContext(r.Context(), "SELECT "+doctorColumns+" FROM doctors WHERE id = ?", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取医生详情失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取医生详情失败")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusNotFound, "医生不存在")
		return
	}
	writeOK(w, http.StatusOK, "", data[0])
}

func (h *Handler) doctorCreate(w http.ResponseWriter, r *http.Request) {
	var in doctorInput
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	if err := validateDoctorInput(in, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	password := *in.Password
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "医生创建失败")
		return
	}
	res, err := h.db.ExecContext(r.Context(),
		"INSERT INTO doctors (phone, password, name, hospital, department, status) VALUES (?, ?, ?, ?, ?, ?)",
		*in.Phone, string(hash), *in.Name, valueOrString(in.Hospital, ""), valueOrString(in.Department, ""), valueOrInt(in.Status, 1),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "医生创建失败")
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "医生创建失败")
		return
	}
	writeOK(w, http.StatusOK, "医生创建成功", map[string]any{"id": id})
}

func (h *Handler) doctorUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	var in doctorInput
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	if err := validateDoctorInput(in, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fields, args := doctorUpdateFields(in)
	if len(fields) == 0 {
		writeError(w, http.StatusBadRequest, "没有要更新的字段")
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	args = append(args, id)
	res, err := h.db.ExecContext(r.Context(), "UPDATE doctors SET "+strings.Join(fields, ", ")+" WHERE id = ?", args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "医生更新失败")
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		writeError(w, http.StatusNotFound, "医生不存在")
		return
	}
	writeOK(w, http.StatusOK, "医生更新成功", nil)
}

func (h *Handler) doctorDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	res, err := h.db.ExecContext(r.Context(), "DELETE FROM doctors WHERE id = ?", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "医生删除失败")
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		writeError(w, http.StatusNotFound, "医生不存在")
		return
	}
	writeOK(w, http.StatusOK, "医生删除成功", nil)
}

func (h *Handler) messages(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.requireRoles(w, r, roleAdmin); !ok {
		return
	}
	action := r.URL.Query().Get("action")
	switch {
	case r.Method == http.MethodGet && action == "list":
		h.messageList(w, r)
	case r.Method == http.MethodGet && action == "detail":
		h.messageDetail(w, r)
	case r.Method == http.MethodPost && action == "reply":
		h.messageReply(w, r)
	case r.Method == http.MethodDelete && (action == "" || action == "delete"):
		h.messageDelete(w, r)
	default:
		methodNotAllowedOrUnknown(w, r, action, "GET, POST, DELETE")
	}
}

const messageColumns = `pm.id, pm.patient_id, pm.patient_name, pm.phone, pm.age,
    pm.province, pm.city, pm.antibody, pm.department, pm.medical_insurance_type,
    pm.content, pm.images, pm.status, pm.created_at, pm.updated_at,
    d.name AS doctor_name, dr.reply_content, dr.created_at AS reply_time`

func messageQuery(extra string) string {
	return "SELECT " + messageColumns + " FROM patient_messages pm " +
		"LEFT JOIN doctor_replies dr ON pm.id = dr.message_id " +
		"LEFT JOIN doctors d ON dr.doctor_id = d.id WHERE 1=1" + extra
}

func (h *Handler) messageList(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	q := messageQuery("")
	args := make([]any, 0, 2)
	if department := strings.TrimSpace(r.URL.Query().Get("department")); department != "" {
		if utf8.RuneCountInString(department) > 50 {
			writeError(w, http.StatusBadRequest, "科室格式不正确")
			return
		}
		q += " AND pm.department = ?"
		args = append(args, department)
	}
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		if !validMessageStatus(status) {
			writeError(w, http.StatusBadRequest, "留言状态不正确")
			return
		}
		q += " AND pm.status = ?"
		args = append(args, status)
	}
	q += " ORDER BY pm.created_at DESC"
	rows, err := h.db.QueryContext(r.Context(), q, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取留言列表失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取留言列表失败")
		return
	}
	writeOK(w, http.StatusOK, "", data)
}

func (h *Handler) messageDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok || h.db == nil {
		if ok && h.db == nil {
			writeError(w, http.StatusInternalServerError, "数据库未配置")
		}
		return
	}
	rows, err := h.db.QueryContext(r.Context(), messageQuery(" AND pm.id = ?"), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取留言详情失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取留言详情失败")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusNotFound, "留言不存在")
		return
	}
	writeOK(w, http.StatusOK, "", data[0])
}

type replyInput struct {
	DoctorID     *int64  `json:"doctor_id"`
	ReplyContent *string `json:"reply_content"`
}

func (h *Handler) messageReply(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	var in replyInput
	if err := httpx.DecodeJSON(w, r, &in, maxJSONBody); err != nil {
		return
	}
	if in.DoctorID == nil || *in.DoctorID <= 0 || in.ReplyContent == nil || strings.TrimSpace(*in.ReplyContent) == "" {
		writeError(w, http.StatusBadRequest, "医生ID和回复内容不能为空")
		return
	}
	content := strings.TrimSpace(*in.ReplyContent)
	if utf8.RuneCountInString(content) > 10000 {
		writeError(w, http.StatusBadRequest, "回复内容过长")
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var messageStatus string
	if err = tx.QueryRowContext(r.Context(),
		"SELECT status FROM patient_messages WHERE id = ? FOR UPDATE", id,
	).Scan(&messageStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "留言不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	if messageStatus != "pending" {
		writeError(w, http.StatusConflict, "留言已处理，不能重复回复")
		return
	}
	var doctorID int64
	if err = tx.QueryRowContext(r.Context(),
		"SELECT id FROM doctors WHERE id = ? AND status = 1", *in.DoctorID,
	).Scan(&doctorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "医生不存在或已禁用")
			return
		}
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	if _, err = tx.ExecContext(r.Context(),
		"INSERT INTO doctor_replies (message_id, doctor_id, reply_content) VALUES (?, ?, ?)",
		id, doctorID, content,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	res, err := tx.ExecContext(r.Context(), "UPDATE patient_messages SET status = 'replied' WHERE id = ? AND status = 'pending'", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	affected, err := res.RowsAffected()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	if affected == 0 {
		writeError(w, http.StatusNotFound, "留言不存在")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "回复失败")
		return
	}
	committed = true
	writeOK(w, http.StatusOK, "回复成功", nil)
}

func (h *Handler) messageDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := queryID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	res, err := h.db.ExecContext(r.Context(), "DELETE FROM patient_messages WHERE id = ?", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "留言删除失败")
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		writeError(w, http.StatusNotFound, "留言不存在")
		return
	}
	writeOK(w, http.StatusOK, "留言删除成功", nil)
}

func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.requireRoles(w, r, roleAdmin); !ok {
		return
	}
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if r.URL.Query().Get("action") != "list" {
		writeError(w, http.StatusBadRequest, "未知操作")
		return
	}
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	q := `SELECT ll.id, ll.user_type, ll.user_id, ll.login_time, ll.ip_address,
        ll.user_agent, ll.status,
        CASE
            WHEN ll.user_type = 'patient' THEN (SELECT name FROM patients WHERE id = ll.user_id)
            WHEN ll.user_type = 'doctor' THEN (SELECT name FROM doctors WHERE id = ll.user_id)
            WHEN ll.user_type IN ('admin', 'super_admin') THEN (SELECT name FROM admins WHERE id = ll.user_id)
            ELSE NULL
        END AS user_name
        FROM login_logs ll WHERE 1=1`
	args := make([]any, 0, 3)
	if userType := firstNonEmpty(r.URL.Query().Get("userType"), r.URL.Query().Get("user_type")); userType != "" {
		if !validLogUserType(userType) {
			writeError(w, http.StatusBadRequest, "用户类型不正确")
			return
		}
		q += " AND ll.user_type = ?"
		args = append(args, userType)
	}
	for _, filter := range []struct {
		key string
		op  string
	}{{"dateFrom", ">="}, {"dateTo", "<="}} {
		if value := strings.TrimSpace(r.URL.Query().Get(filter.key)); value != "" {
			if _, err := time.Parse("2006-01-02", value); err != nil {
				writeError(w, http.StatusBadRequest, "日期格式不正确")
				return
			}
			q += " AND DATE(ll.login_time) " + filter.op + " ?"
			args = append(args, value)
		}
	}
	q += " ORDER BY ll.login_time DESC LIMIT 100"
	rows, err := h.db.QueryContext(r.Context(), q, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取日志列表失败")
		return
	}
	data, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取日志列表失败")
		return
	}
	writeOK(w, http.StatusOK, "", data)
}

func (h *Handler) doctorPatients(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.requireRoles(w, r, roleDoctor, roleAdmin); !ok {
		return
	}
	action := r.URL.Query().Get("action")
	switch {
	case r.Method == http.MethodGet && action == "list":
		h.patientList(w, r, true)
	case r.Method == http.MethodGet && action == "detail":
		h.patientDetail(w, r)
	case r.Method == http.MethodGet && action == "search":
		// The old doctor endpoint uses keyword and returns an unpaginated array.
		if r.URL.Query().Get("search") == "" {
			q := r.URL.Query()
			if keyword := q.Get("keyword"); keyword != "" {
				q.Set("search", keyword)
				r.URL.RawQuery = q.Encode()
			}
		}
		h.patientList(w, r, false)
	case r.Method == http.MethodGet && action == "stats":
		h.patientStats(w, r)
	case r.Method == http.MethodPost && action == "create":
		h.patientCreate(w, r)
	case r.Method == http.MethodPost && action == "update":
		h.patientUpdate(w, r)
	case r.Method == http.MethodDelete && (action == "" || action == "delete"):
		h.patientDelete(w, r)
	default:
		methodNotAllowedOrUnknown(w, r, action, "GET, POST, DELETE")
	}
}

func (h *Handler) patientStats(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeError(w, http.StatusInternalServerError, "数据库未配置")
		return
	}
	var total, low int64
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM patients").Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "获取统计数据失败")
		return
	}
	if err := h.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM patients WHERE baseline_activity < ?", 5).Scan(&low); err != nil {
		writeError(w, http.StatusInternalServerError, "获取统计数据失败")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), "SELECT hemophilia_type, COUNT(*) AS count FROM patients GROUP BY hemophilia_type")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取统计数据失败")
		return
	}
	types, err := rowsToMaps(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "获取统计数据失败")
		return
	}
	writeOK(w, http.StatusOK, "", map[string]any{"totalPatients": total, "lowActivityPatients": low, "typeStats": types})
}

func validatePatientInput(in patientInput, create bool) error {
	if create {
		if in.Phone == nil || strings.TrimSpace(*in.Phone) == "" || in.Name == nil || strings.TrimSpace(*in.Name) == "" {
			return errors.New("手机号和姓名不能为空")
		}
		if err := validateManagedPassword(in.Password, true); err != nil {
			return err
		}
	}
	if in.Phone != nil {
		phone := strings.TrimSpace(*in.Phone)
		if !phonePattern.MatchString(phone) {
			return errors.New("手机号格式不正确")
		}
		*in.Phone = phone
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 50 {
			return errors.New("姓名格式不正确")
		}
		*in.Name = name
	}
	if !create && in.Password != nil {
		if err := validateManagedPassword(in.Password, false); err != nil {
			return err
		}
	}
	if in.Gender != nil && !validGender(*in.Gender) {
		return errors.New("性别格式不正确")
	}
	if in.Age != nil && (*in.Age < 0 || *in.Age > 120) {
		return errors.New("年龄必须在0-120之间")
	}
	if in.HemophiliaType != nil && !validHemophiliaType(*in.HemophiliaType) {
		return errors.New("血友病类型不正确")
	}
	if in.Province != nil && utf8.RuneCountInString(*in.Province) > 50 || in.City != nil && utf8.RuneCountInString(*in.City) > 50 {
		return errors.New("省份或城市格式不正确")
	}
	if in.Weight != nil && (*in.Weight < 0 || *in.Weight > 300) {
		return errors.New("体重必须在0-300之间")
	}
	if in.BaselineActivity != nil && (*in.BaselineActivity < 0 || *in.BaselineActivity > 100) {
		return errors.New("基础活性必须在0-100之间")
	}
	if in.HalfLife != nil && (*in.HalfLife < 0 || *in.HalfLife > 1000) {
		return errors.New("半衰期格式不正确")
	}
	if in.RecoveryRate != nil && (*in.RecoveryRate < 0 || *in.RecoveryRate > 1000) {
		return errors.New("回收率格式不正确")
	}
	if in.Inhibitor != nil && (*in.Inhibitor != 0 && *in.Inhibitor != 1) {
		return errors.New("抑制物格式不正确")
	}
	return nil
}

func patientUpdateFields(in patientInput) ([]string, []any) {
	fields := make([]string, 0, 13)
	args := make([]any, 0, 13)
	if in.Phone != nil {
		fields, args = append(fields, "phone = ?"), append(args, *in.Phone)
	}
	if in.Name != nil {
		fields, args = append(fields, "name = ?"), append(args, *in.Name)
	}
	if in.Gender != nil {
		fields, args = append(fields, "gender = ?"), append(args, *in.Gender)
	}
	if in.Age != nil {
		fields, args = append(fields, "age = ?"), append(args, *in.Age)
	}
	if in.HemophiliaType != nil {
		fields, args = append(fields, "hemophilia_type = ?"), append(args, *in.HemophiliaType)
	}
	if in.Province != nil {
		fields, args = append(fields, "province = ?"), append(args, *in.Province)
	}
	if in.City != nil {
		fields, args = append(fields, "city = ?"), append(args, *in.City)
	}
	if in.Weight != nil {
		fields, args = append(fields, "weight = ?"), append(args, *in.Weight)
	}
	if in.BaselineActivity != nil {
		fields, args = append(fields, "baseline_activity = ?"), append(args, *in.BaselineActivity)
	}
	if in.HalfLife != nil {
		fields, args = append(fields, "half_life = ?"), append(args, *in.HalfLife)
	}
	if in.RecoveryRate != nil {
		fields, args = append(fields, "recovery_rate = ?"), append(args, *in.RecoveryRate)
	}
	if in.Inhibitor != nil {
		fields, args = append(fields, "inhibitor = ?"), append(args, *in.Inhibitor)
	}
	if in.Password != nil && *in.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost)
		if err == nil {
			fields, args = append(fields, "password = ?"), append(args, string(hash))
		}
	}
	return fields, args
}

func validateDoctorInput(in doctorInput, create bool) error {
	if create && (in.Name == nil || strings.TrimSpace(*in.Name) == "" || in.Phone == nil || strings.TrimSpace(*in.Phone) == "") {
		return errors.New("姓名和手机号不能为空")
	}
	if create {
		if err := validateManagedPassword(in.Password, true); err != nil {
			return err
		}
	}
	if in.Phone != nil {
		phone := strings.TrimSpace(*in.Phone)
		if !phonePattern.MatchString(phone) {
			return errors.New("手机号格式不正确")
		}
		*in.Phone = phone
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 50 {
			return errors.New("姓名格式不正确")
		}
		*in.Name = name
	}
	if !create && in.Password != nil {
		if err := validateManagedPassword(in.Password, false); err != nil {
			return err
		}
	}
	if in.Hospital != nil && utf8.RuneCountInString(strings.TrimSpace(*in.Hospital)) > 100 {
		return errors.New("医院格式不正确")
	}
	if in.Department != nil && utf8.RuneCountInString(strings.TrimSpace(*in.Department)) > 50 {
		return errors.New("科室格式不正确")
	}
	if in.Status != nil && *in.Status != 0 && *in.Status != 1 {
		return errors.New("状态格式不正确")
	}
	return nil
}

// validateManagedPassword applies the password policy to credentials created
// or changed from the administrator dashboard.  Passwords are never defaulted
// because a shared/default credential would immediately grant access to a new
// account.  Eight bytes is the minimum bcrypt-safe policy, and requiring two
// character classes rejects the most common weak values while keeping the
// policy usable for existing clients.
func validateManagedPassword(value *string, required bool) error {
	if value == nil || strings.TrimSpace(*value) == "" {
		if required {
			return errors.New("必须提供密码")
		}
		if value != nil {
			return errors.New("密码不能为空")
		}
		return nil
	}
	if utf8.RuneCountInString(*value) < 8 || len([]byte(*value)) > 72 {
		return errors.New("密码长度必须为8-72个字符（UTF-8不超过72字节）")
	}
	var classes uint8
	for _, r := range *value {
		switch {
		case unicode.IsLetter(r):
			classes |= 1
		case unicode.IsDigit(r):
			classes |= 2
		default:
			classes |= 4
		}
	}
	if classes != 3 && classes != 5 && classes != 6 && classes != 7 {
		return errors.New("密码至少需要包含两类字符（字母、数字或符号）")
	}
	return nil
}

func doctorUpdateFields(in doctorInput) ([]string, []any) {
	fields := make([]string, 0, 6)
	args := make([]any, 0, 6)
	if in.Phone != nil {
		fields, args = append(fields, "phone = ?"), append(args, *in.Phone)
	}
	if in.Name != nil {
		fields, args = append(fields, "name = ?"), append(args, *in.Name)
	}
	if in.Hospital != nil {
		fields, args = append(fields, "hospital = ?"), append(args, strings.TrimSpace(*in.Hospital))
	}
	if in.Department != nil {
		fields, args = append(fields, "department = ?"), append(args, strings.TrimSpace(*in.Department))
	}
	if in.Status != nil {
		fields, args = append(fields, "status = ?"), append(args, *in.Status)
	}
	if in.Password != nil && *in.Password != "" {
		if hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost); err == nil {
			fields, args = append(fields, "password = ?"), append(args, string(hash))
		}
	}
	return fields, args
}

func (h *Handler) requireRoles(w http.ResponseWriter, r *http.Request, roles ...string) (auth.Principal, bool) {
	if h.tokens == nil {
		writeError(w, http.StatusInternalServerError, "认证服务未配置")
		return auth.Principal{}, false
	}
	p, err := h.tokens.Authenticate(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "请先登录")
		return auth.Principal{}, false
	}
	for _, role := range roles {
		if p.Role == role {
			return p, true
		}
	}
	writeError(w, http.StatusForbidden, "没有权限执行此操作")
	return auth.Principal{}, false
}

func queryID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	value := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("id"), r.URL.Query().Get("patient_id")))
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "ID不能为空且必须为正整数")
		return 0, false
	}
	return id, true
}

func parsePagination(pageValue, sizeValue string) (int, int, error) {
	page, pageSize := defaultPage, defaultPageSize
	var err error
	if pageValue != "" {
		page, err = strconv.Atoi(pageValue)
		if err != nil || page < 1 {
			return 0, 0, errors.New("页码必须为正整数")
		}
	}
	if sizeValue != "" {
		pageSize, err = strconv.Atoi(sizeValue)
		if err != nil || pageSize < 1 || pageSize > maxPageSize {
			return 0, 0, fmt.Errorf("每页数量必须在1-%d之间", maxPageSize)
		}
	}
	return page, pageSize, nil
}

func rowsToMaps(rows *sql.Rows) ([]map[string]any, error) {
	if rows == nil {
		return []map[string]any{}, nil
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		item := make(map[string]any, len(columns))
		for i, name := range columns {
			item[name] = normalizeSQLValue(values[i])
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func normalizeSQLValue(value any) any {
	if bytes, ok := value.([]byte); ok {
		return string(bytes)
	}
	return value
}

func comparePassword(stored, password string) bool {
	if strings.HasPrefix(stored, "$2y$") {
		stored = "$2a$" + strings.TrimPrefix(stored, "$2y$")
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	return httpx.RequireMethod(w, r, method)
}

func methodNotAllowedOrUnknown(w http.ResponseWriter, r *http.Request, action, allowed string) {
	if action == "" {
		w.Header().Set("Allow", allowed)
		writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		return
	}
	writeError(w, http.StatusBadRequest, "未知操作")
}

func writeOK(w http.ResponseWriter, status int, message string, data any) {
	httpx.JSON(w, status, true, message, data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	httpx.JSON(w, status, false, message, nil)
}

func remoteAddress(r *http.Request) string {
	if r == nil {
		return ""
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		return truncate(strings.TrimSpace(strings.Split(forwarded, ",")[0]), 45)
	}
	return truncate(hostOnly(r.RemoteAddr), 45)
}

// hostOnly drops the ephemeral TCP port from a RemoteAddr so the audit log
// records an address (legacy PHP used REMOTE_ADDR, which has no port).
func hostOnly(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return strings.Trim(address, "[]")
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func validGender(value string) bool { return value == "male" || value == "female" }

func validHemophiliaType(value string) bool { return value == "A" || value == "B" || value == "VWD" }

func validMessageStatus(value string) bool {
	return value == "pending" || value == "replied" || value == "withdrawn"
}

func validLogUserType(value string) bool {
	return value == "patient" || value == "admin" || value == "doctor" || value == "super_admin"
}

func valueOrString(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return strings.TrimSpace(*value)
}

func valueOrInt(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
}

func valueOrFloat(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstValue(values map[string][]string, key string) string {
	if values == nil || len(values[key]) == 0 {
		return ""
	}
	return values[key][0]
}
