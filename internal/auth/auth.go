package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/httpx"

	"golang.org/x/crypto/bcrypt"
)

const (
	maxLoginAttempts = 5
	lockoutDuration  = 15 * time.Minute
	maxRequestBody   = 1 << 20
)

type legacyResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type routeHandler func(http.ResponseWriter, *http.Request)

// Register attaches all authentication/profile endpoints and their legacy
// aliases to mux. Every handler uses the supplied database and token manager;
// no package-global database or identity state is used.
func Register(mux *http.ServeMux, db *sql.DB, tokens *TokenManager) {
	if mux == nil {
		return
	}
	register := func(paths []string, handler routeHandler) {
		for _, path := range paths {
			mux.HandleFunc(path, handler)
		}
	}

	register([]string{
		"/api/patient_register.php",
		"/patient_register.php",
		"/患者注射与活性动态/api/patient_register.php",
		"/患者留言/api/patient_register.php",
		"/api/auth/patient/register",
	}, func(w http.ResponseWriter, r *http.Request) { patientRegister(w, r, db, tokens) })
	register([]string{
		"/api/patient_login.php",
		"/patient_login.php",
		"/患者注射与活性动态/api/patient_login.php",
		"/患者留言/api/patient_login.php",
		"/api/auth/patient/login",
	}, func(w http.ResponseWriter, r *http.Request) { patientLogin(w, r, db, tokens) })
	register([]string{
		"/api/doctor_login.php",
		"/doctor_login.php",
		"/医生查看留言/api/doctor_login.php",
		"/医生管理系统/api/doctor_login.php",
		"/api/auth/doctor/login",
	}, func(w http.ResponseWriter, r *http.Request) { doctorLogin(w, r, db, tokens) })
	register([]string{
		"/api/get_patient_info.php",
		"/get_patient_info.php",
		"/患者个人信息/api/get_patient_info.php",
		"/患者留言/api/get_patient_info.php",
		"/api/profile/patient",
	}, func(w http.ResponseWriter, r *http.Request) { getPatientInfo(w, r, db, tokens) })
	register([]string{
		"/api/update_patient_info.php",
		"/update_patient_info.php",
		"/患者个人信息/api/update_patient_info.php",
		"/患者注射与活性动态/api/update_patient_info.php",
		"/api/profile/patient/update",
	}, func(w http.ResponseWriter, r *http.Request) { updatePatientInfo(w, r, db, tokens) })
	register([]string{
		"/api/get_doctor_info.php",
		"/get_doctor_info.php",
		"/医生查看留言/api/get_doctor_info.php",
		"/医生管理系统/api/get_doctor_info.php",
		"/api/profile/doctor",
	}, func(w http.ResponseWriter, r *http.Request) { getDoctorInfo(w, r, db, tokens) })
	register([]string{
		"/api/update_doctor_info.php",
		"/update_doctor_info.php",
		"/医生查看留言/api/update_doctor_info.php",
		"/医生管理系统/api/update_doctor_info.php",
		"/api/profile/doctor/update",
	}, func(w http.ResponseWriter, r *http.Request) { updateDoctorInfo(w, r, db, tokens) })
}

func patientRegister(w http.ResponseWriter, r *http.Request, db *sql.DB, _ *TokenManager) {
	if !method(w, r, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	phone, err := requiredString(body, "phone")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	password, err := requiredString(body, "password")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	name, err := requiredString(body, "name")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	genderValue, err := requiredString(body, "gender")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	gender, ok := normalizeGender(genderValue)
	if !ok {
		respond(w, http.StatusBadRequest, false, "性别不正确", nil)
		return
	}
	ageValue, err := requiredNumber(body, "age")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	age, err := integer(ageValue, "age")
	if err != nil || !validRange(float64(age), 0, 120) {
		respond(w, http.StatusBadRequest, false, "年龄必须在0-120之间", nil)
		return
	}
	hemophiliaType, err := requiredString(body, "hemophilia_type")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !validHemophiliaType(hemophiliaType) {
		respond(w, http.StatusBadRequest, false, "血友病类型不正确", nil)
		return
	}
	province, err := requiredString(body, "province")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	city, err := requiredString(body, "city")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	inhibitorValue, err := requiredNumber(body, "inhibitor")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	inhibitor, err := integer(inhibitorValue, "inhibitor")
	if err != nil || (inhibitor != 0 && inhibitor != 1) {
		respond(w, http.StatusBadRequest, false, "抑制物参数不正确", nil)
		return
	}
	baseline, err := requiredNumber(body, "baseline_activity")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !validRange(baseline, 0, 100) {
		respond(w, http.StatusBadRequest, false, "基础活性必须在0-100之间", nil)
		return
	}
	weight, err := requiredNumber(body, "weight")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !validRange(weight, 0, 300) {
		respond(w, http.StatusBadRequest, false, "体重必须在0-300之间", nil)
		return
	}
	if !validPhone(phone) {
		respond(w, http.StatusBadRequest, false, "手机号格式不正确", nil)
		return
	}
	if len([]byte(password)) < 6 {
		respond(w, http.StatusBadRequest, false, "密码长度至少6位", nil)
		return
	}
	if len([]byte(password)) > 72 {
		respond(w, http.StatusBadRequest, false, "密码长度不能超过72字节", nil)
		return
	}

	halfLife, hasHalfLife, err := optionalNumber(body, "half_life")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	recoveryRate, hasRecoveryRate, err := optionalNumber(body, "recovery_rate")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if hasHalfLife && !validRange(halfLife, 0, 10000) {
		respond(w, http.StatusBadRequest, false, "半衰期范围不正确", nil)
		return
	}
	if hasRecoveryRate && !validRange(recoveryRate, 0, 10000) {
		respond(w, http.StatusBadRequest, false, "回收率范围不正确", nil)
		return
	}
	if !hasHalfLife {
		halfLife = 12
		if hemophiliaType == "B" {
			halfLife = 24
		}
	}
	if !hasRecoveryRate {
		recoveryRate = 200
		if hemophiliaType == "B" {
			recoveryRate = 100
		}
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}

	var existingID int64
	err = db.QueryRow("SELECT id FROM patients WHERE phone = ?", phone).Scan(&existingID)
	if err == nil {
		respond(w, http.StatusConflict, false, "该手机号已被注册", nil)
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusInternalServerError, false, "注册失败，请稍后重试", nil)
		return
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "注册失败，请稍后重试", nil)
		return
	}
	result, err := db.Exec(`INSERT INTO patients
        (phone, password, name, gender, age, hemophilia_type, province, city,
         half_life, recovery_rate, inhibitor, baseline_activity, weight, registration_date)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())`,
		phone, string(hashed), name, gender, age, hemophiliaType, province, city,
		halfLife, recoveryRate, inhibitor, baseline, weight)
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "注册失败，请稍后重试", nil)
		return
	}
	patientID, err := result.LastInsertId()
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "注册失败，请稍后重试", nil)
		return
	}
	if err := insertLoginLog(db, "patient", patientID, r, "success"); err != nil {
		respond(w, http.StatusInternalServerError, false, "注册失败，请稍后重试", nil)
		return
	}
	respond(w, http.StatusOK, true, "注册成功", map[string]any{"id": patientID, "phone": phone, "name": name})
}

func patientLogin(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !method(w, r, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	phone, phoneOK, err := optionalString(body, "phone")
	if err != nil || !phoneOK || phone == "" {
		respond(w, http.StatusBadRequest, false, "手机号和密码不能为空", nil)
		return
	}
	password, passwordOK, err := optionalString(body, "password")
	if err != nil || !passwordOK || password == "" {
		respond(w, http.StatusBadRequest, false, "手机号和密码不能为空", nil)
		return
	}
	if !validPhone(phone) {
		respond(w, http.StatusBadRequest, false, "手机号格式不正确", nil)
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	// Preserve the identifiers used by the PHP patient endpoint so an
	// in-progress lockout survives the migration. Doctor identifiers keep the
	// PHP doctor_ prefix to avoid sharing a patient's lockout bucket.
	identifier := phone
	status, err := checkLoginRate(db, identifier)
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if status.Locked {
		respond(w, http.StatusTooManyRequests, false, rateMessage(status), nil)
		return
	}
	var p patientRecord
	err = db.QueryRow(`SELECT id, phone, password, name, gender, age, hemophilia_type,
        province, city, half_life, recovery_rate, inhibitor, baseline_activity, weight
        FROM patients WHERE phone = ?`, phone).Scan(p.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respondLoginFailure(w, r, db, identifier, "手机号或密码错误")
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if !comparePassword(p.Password, password) {
		respondLoginFailure(w, r, db, identifier, "手机号或密码错误")
		return
	}
	if err := clearLoginFailures(db, identifier); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if err := insertLoginLog(db, "patient", p.ID, r, "success"); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	data, err := p.data()
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if tokens == nil {
		respond(w, http.StatusInternalServerError, false, "认证服务未配置", nil)
		return
	}
	token, expiresAt, err := tokens.Issue(p.ID, "patient")
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	data["token"] = token
	data["expires_at"] = expiresAt.UTC()
	respond(w, http.StatusOK, true, "登录成功", data)
}

func doctorLogin(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !method(w, r, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	phone, phoneOK, err := optionalString(body, "phone")
	if err != nil || !phoneOK || phone == "" {
		respond(w, http.StatusBadRequest, false, "手机号和密码不能为空", nil)
		return
	}
	password, passwordOK, err := optionalString(body, "password")
	if err != nil || !passwordOK || password == "" {
		respond(w, http.StatusBadRequest, false, "手机号和密码不能为空", nil)
		return
	}
	if !validPhone(phone) {
		respond(w, http.StatusBadRequest, false, "手机号格式不正确", nil)
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	identifier := "doctor_" + phone
	status, err := checkLoginRate(db, identifier)
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if status.Locked {
		respond(w, http.StatusTooManyRequests, false, rateMessage(status), nil)
		return
	}
	var d doctorRecord
	err = db.QueryRow(`SELECT id, phone, password, name, hospital, department, status
        FROM doctors WHERE phone = ?`, phone).Scan(d.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respondLoginFailure(w, r, db, identifier, "手机号或密码错误")
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if !d.Status.Valid || d.Status.Int64 != 1 {
		respond(w, http.StatusForbidden, false, "账号已被禁用，请联系管理员", nil)
		return
	}
	if !comparePassword(d.Password, password) {
		respondLoginFailure(w, r, db, identifier, "手机号或密码错误")
		return
	}
	if err := clearLoginFailures(db, identifier); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if _, err := db.Exec("UPDATE doctors SET updated_at = NOW() WHERE id = ?", d.ID); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if err := insertLoginLog(db, "doctor", d.ID, r, "success"); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if tokens == nil {
		respond(w, http.StatusInternalServerError, false, "认证服务未配置", nil)
		return
	}
	token, expiresAt, err := tokens.Issue(d.ID, "doctor")
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	data := map[string]any{"id": d.ID, "phone": d.Phone, "name": d.Name, "hospital": d.Hospital, "department": d.Department, "token": token, "expires_at": expiresAt.UTC()}
	respond(w, http.StatusOK, true, "登录成功", data)
}

func getPatientInfo(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !methodAny(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	id, err := requestID(r, body, "patient_id")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !authorizeSubject(w, r, tokens, id, "patient") {
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	var p patientProfileRecord
	err = db.QueryRow(`SELECT id, phone, name, gender, age, hemophilia_type, province,
        city, half_life, recovery_rate, inhibitor, baseline_activity, weight
        FROM patients WHERE id = ?`, id).Scan(p.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, false, "患者不存在", nil)
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "获取信息失败，请稍后重试", nil)
		return
	}
	data, err := p.data()
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "获取信息失败，请稍后重试", nil)
		return
	}
	respond(w, http.StatusOK, true, "获取成功", data)
}

func updatePatientInfo(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !method(w, r, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	id, err := requestID(r, body, "patient_id")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !authorizeSubject(w, r, tokens, id, "patient") {
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	sets := make([]string, 0, 10)
	args := make([]any, 0, 11)
	addString := func(field string) error {
		value, present, err := optionalString(body, field)
		if err != nil {
			return err
		}
		if present {
			if value == "" {
				return fmt.Errorf("%s 不能为空", field)
			}
			sets = append(sets, field+" = ?")
			args = append(args, value)
		}
		return nil
	}
	if err := addString("name"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if value, present, err := optionalString(body, "gender"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	} else if present {
		gender, ok := normalizeGender(value)
		if !ok {
			respond(w, http.StatusBadRequest, false, "性别不正确", nil)
			return
		}
		sets = append(sets, "gender = ?")
		args = append(args, gender)
	}
	if err := addString("province"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if err := addString("city"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if value, present, err := optionalInteger(body, "age"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	} else if present {
		if !validRange(float64(value), 0, 120) {
			respond(w, http.StatusBadRequest, false, "年龄必须在0-120之间", nil)
			return
		}
		sets = append(sets, "age = ?")
		args = append(args, value)
	}
	for _, field := range []struct {
		name      string
		min, max  float64
		errorText string
	}{
		{name: "weight", min: 0, max: 300, errorText: "体重必须在0-300之间"},
		{name: "baseline_activity", min: 0, max: 100, errorText: "基础活性必须在0-100之间"},
		{name: "half_life", min: 0, max: 10000, errorText: "半衰期范围不正确"},
		{name: "recovery_rate", min: 0, max: 10000, errorText: "回收率范围不正确"},
	} {
		value, present, err := optionalNumber(body, field.name)
		if err != nil {
			respondError(w, http.StatusBadRequest, err)
			return
		}
		if present {
			if !validRange(value, field.min, field.max) {
				respond(w, http.StatusBadRequest, false, field.errorText, nil)
				return
			}
			sets = append(sets, field.name+" = ?")
			args = append(args, value)
		}
	}
	if value, present, err := optionalInteger(body, "inhibitor"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	} else if present {
		if value != 0 && value != 1 {
			respond(w, http.StatusBadRequest, false, "抑制物参数不正确", nil)
			return
		}
		sets = append(sets, "inhibitor = ?")
		args = append(args, value)
	}
	if len(sets) == 0 {
		respond(w, http.StatusBadRequest, false, "没有要更新的字段", nil)
		return
	}
	args = append(args, id)
	if _, err := db.Exec("UPDATE patients SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		respond(w, http.StatusInternalServerError, false, "更新失败，请稍后重试", nil)
		return
	}
	var p patientProfileRecord
	err = db.QueryRow(`SELECT id, phone, name, gender, age, hemophilia_type, province,
        city, half_life, recovery_rate, inhibitor, baseline_activity, weight
        FROM patients WHERE id = ?`, id).Scan(p.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, false, "患者不存在", nil)
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "更新失败，请稍后重试", nil)
		return
	}
	data, err := p.data()
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "更新失败，请稍后重试", nil)
		return
	}
	respond(w, http.StatusOK, true, "更新成功", data)
}

func getDoctorInfo(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !methodAny(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	id, err := requestID(r, body, "doctor_id")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !authorizeSubject(w, r, tokens, id, "doctor") {
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	var d doctorProfileRecord
	err = db.QueryRow(`SELECT id, name, phone, hospital, department, status, created_at
        FROM doctors WHERE id = ? AND status = 1`, id).Scan(d.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, false, "医生不存在", nil)
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "获取信息失败，请稍后重试", nil)
		return
	}
	respond(w, http.StatusOK, true, "获取成功", d.data())
}

func updateDoctorInfo(w http.ResponseWriter, r *http.Request, db *sql.DB, tokens *TokenManager) {
	if !method(w, r, http.MethodPost) {
		return
	}
	body, err := decodePayload(r)
	if err != nil {
		respond(w, http.StatusBadRequest, false, "请求数据格式不正确", nil)
		return
	}
	id, err := requestID(r, body, "doctor_id")
	if err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	}
	if !authorizeSubject(w, r, tokens, id, "doctor") {
		return
	}
	if db == nil {
		respond(w, http.StatusInternalServerError, false, "数据库未配置", nil)
		return
	}
	sets := make([]string, 0, 4)
	args := make([]any, 0, 5)
	for _, field := range []string{"name", "hospital", "department"} {
		value, present, err := optionalString(body, field)
		if err != nil {
			respondError(w, http.StatusBadRequest, err)
			return
		}
		if present {
			if value == "" {
				respond(w, http.StatusBadRequest, false, field+" 不能为空", nil)
				return
			}
			sets = append(sets, field+" = ?")
			args = append(args, value)
		}
	}
	if value, present, err := optionalString(body, "phone"); err != nil {
		respondError(w, http.StatusBadRequest, err)
		return
	} else if present {
		if !validPhone(value) {
			respond(w, http.StatusBadRequest, false, "手机号格式不正确", nil)
			return
		}
		sets = append(sets, "phone = ?")
		args = append(args, value)
	}
	if len(sets) == 0 {
		respond(w, http.StatusBadRequest, false, "没有要更新的字段", nil)
		return
	}
	args = append(args, id)
	if _, err := db.Exec("UPDATE doctors SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		respond(w, http.StatusInternalServerError, false, "更新失败，请稍后重试", nil)
		return
	}
	var d doctorProfileRecord
	err = db.QueryRow(`SELECT id, name, phone, hospital, department, status, created_at
        FROM doctors WHERE id = ? AND status = 1`, id).Scan(d.scanArgs()...)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, false, "医生不存在", nil)
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "更新失败，请稍后重试", nil)
		return
	}
	respond(w, http.StatusOK, true, "更新成功", d.data())
}

func decodePayload(r *http.Request) (payload, error) {
	body := make(payload)
	if r == nil || r.Body == nil {
		return body, nil
	}
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "application/json") {
		decoder := json.NewDecoder(io.LimitReader(r.Body, maxRequestBody))
		decoder.UseNumber()
		if err := decoder.Decode(&body); err != nil {
			if errors.Is(err, io.EOF) {
				return body, nil
			}
			return nil, err
		}
		return body, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	for key, values := range r.Form {
		if len(values) > 0 {
			body[key] = values[0]
		}
	}
	return body, nil
}

func method(w http.ResponseWriter, r *http.Request, expected string) bool {
	if r != nil && r.Method == http.MethodOptions {
		cors(w)
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	if r == nil || r.Method != expected {
		respond(w, http.StatusMethodNotAllowed, false, "请求方法不允许", nil)
		return false
	}
	cors(w)
	return true
}

func methodAny(w http.ResponseWriter, r *http.Request, expected ...string) bool {
	if r != nil && r.Method == http.MethodOptions {
		cors(w)
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	for _, method := range expected {
		if r != nil && r.Method == method {
			cors(w)
			return true
		}
	}
	respond(w, http.StatusMethodNotAllowed, false, "请求方法不允许", nil)
	return false
}

func cors(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

func respond(w http.ResponseWriter, status int, success bool, message string, data any) {
	cors(w)
	httpx.WriteJSON(w, status, legacyResponse{Success: success, Message: message, Data: data})
}

func respondError(w http.ResponseWriter, status int, err error) {
	if err == nil {
		respond(w, status, false, "请求参数不正确", nil)
		return
	}
	respond(w, status, false, err.Error(), nil)
}

func requestID(r *http.Request, body payload, field string) (int64, error) {
	value, ok := body[field]
	if (!ok || value == nil) && field != "id" {
		value, ok = body["id"]
	}
	if !ok || value == nil {
		value = r.URL.Query().Get(field)
		if value == "" && field != "id" {
			value = r.URL.Query().Get("id")
		}
	}
	n, valid, supported := number(value)
	if !supported || !valid {
		if value == nil || value == "" {
			return 0, fmt.Errorf("%s不能为空", field)
		}
		return 0, fmt.Errorf("%s格式不正确", field)
	}
	id, err := integer(n, field)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s格式不正确", field)
	}
	return id, nil
}

func authorizeSubject(w http.ResponseWriter, r *http.Request, tokens *TokenManager, id int64, role string) bool {
	if tokens == nil {
		respond(w, http.StatusUnauthorized, false, "登录已过期，请重新登录", nil)
		return false
	}
	principal, err := tokens.Authenticate(r)
	if err != nil {
		respond(w, http.StatusUnauthorized, false, "登录已过期，请重新登录", nil)
		return false
	}
	if principal.Role != role {
		respond(w, http.StatusForbidden, false, "无权访问该资料", nil)
		return false
	}
	if principal.UserID != id {
		respond(w, http.StatusForbidden, false, "无权访问该资料", nil)
		return false
	}
	return true
}

func validHemophiliaType(value string) bool {
	switch value {
	case "A", "B", "VWD":
		return true
	default:
		return false
	}
}

// PHP's password_hash historically emits the $2y$ bcrypt marker. Go's
// bcrypt implementation accepts the same hash semantics, but normalizing
// the marker keeps compatibility across x/crypto versions.
func comparePassword(stored, password string) bool {
	if strings.HasPrefix(stored, "$2y$") {
		stored = "$2a$" + strings.TrimPrefix(stored, "$2y$")
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil
}

type patientRecord struct {
	ID             int64
	Phone          string
	Password       string
	Name           string
	Gender         string
	Age            int64
	HemophiliaType string
	Province       string
	City           string
	HalfLife       sql.NullFloat64
	RecoveryRate   sql.NullFloat64
	Inhibitor      sql.NullInt64
	Baseline       sql.NullFloat64
	Weight         sql.NullFloat64
}

func (p *patientRecord) scanArgs() []any {
	return []any{&p.ID, &p.Phone, &p.Password, &p.Name, &p.Gender, &p.Age, &p.HemophiliaType, &p.Province, &p.City, &p.HalfLife, &p.RecoveryRate, &p.Inhibitor, &p.Baseline, &p.Weight}
}

func (p patientRecord) data() (map[string]any, error) {
	return map[string]any{
		"id": p.ID, "phone": p.Phone, "name": p.Name,
		"gender": genderDisplay(p.Gender), "age": p.Age,
		"hemophilia_type": p.HemophiliaType, "province": p.Province, "city": p.City,
		"half_life": nullableFloat(p.HalfLife), "recovery_rate": nullableFloat(p.RecoveryRate),
		"inhibitor": nullableInt(p.Inhibitor), "baseline_activity": nullableFloat(p.Baseline), "weight": nullableFloat(p.Weight),
	}, nil
}

type patientProfileRecord struct {
	ID             int64
	Phone          string
	Name           string
	Gender         string
	Age            int64
	HemophiliaType string
	Province       string
	City           string
	HalfLife       sql.NullFloat64
	RecoveryRate   sql.NullFloat64
	Inhibitor      sql.NullInt64
	Baseline       sql.NullFloat64
	Weight         sql.NullFloat64
}

func (p *patientProfileRecord) scanArgs() []any {
	return []any{&p.ID, &p.Phone, &p.Name, &p.Gender, &p.Age, &p.HemophiliaType, &p.Province, &p.City, &p.HalfLife, &p.RecoveryRate, &p.Inhibitor, &p.Baseline, &p.Weight}
}

func (p patientProfileRecord) data() (map[string]any, error) {
	return map[string]any{
		"id": p.ID, "phone": p.Phone, "name": p.Name,
		"gender": genderDisplay(p.Gender), "age": p.Age,
		"hemophilia_type": p.HemophiliaType, "province": p.Province, "city": p.City,
		"half_life": nullableFloat(p.HalfLife), "recovery_rate": nullableFloat(p.RecoveryRate),
		"inhibitor": nullableInt(p.Inhibitor), "baseline_activity": nullableFloat(p.Baseline), "weight": nullableFloat(p.Weight),
	}, nil
}

func genderDisplay(gender string) string {
	if gender == "male" {
		return "男"
	}
	if gender == "female" {
		return "女"
	}
	return gender
}

func nullableFloat(value sql.NullFloat64) any {
	if value.Valid {
		return value.Float64
	}
	return nil
}

func nullableInt(value sql.NullInt64) any {
	if value.Valid {
		return value.Int64
	}
	return nil
}

type doctorRecord struct {
	ID         int64
	Phone      string
	Password   string
	Name       string
	Hospital   string
	Department string
	Status     sql.NullInt64
}

func (d *doctorRecord) scanArgs() []any {
	return []any{&d.ID, &d.Phone, &d.Password, &d.Name, &d.Hospital, &d.Department, &d.Status}
}

type doctorProfileRecord struct {
	ID         int64
	Name       string
	Phone      string
	Hospital   string
	Department string
	Status     sql.NullInt64
	CreatedAt  any
}

func (d *doctorProfileRecord) scanArgs() []any {
	return []any{&d.ID, &d.Name, &d.Phone, &d.Hospital, &d.Department, &d.Status, &d.CreatedAt}
}

func (d doctorProfileRecord) data() map[string]any {
	data := map[string]any{"id": d.ID, "name": d.Name, "phone": d.Phone, "hospital": d.Hospital, "department": d.Department, "status": d.Status.Int64}
	if d.CreatedAt != nil {
		switch value := d.CreatedAt.(type) {
		case time.Time:
			data["created_at"] = value.UTC()
		case []byte:
			data["created_at"] = string(value)
		default:
			data["created_at"] = value
		}
	}
	return data
}

var ensuredLoginTables sync.Map

func ensureLoginAttempts(db *sql.DB) error {
	if _, ok := ensuredLoginTables.Load(db); ok {
		return nil
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS login_attempts (
        id BIGINT AUTO_INCREMENT PRIMARY KEY,
        identifier VARCHAR(120) NOT NULL,
        ip_address VARCHAR(45) NOT NULL,
        created_at DATETIME NOT NULL,
        locked_until DATETIME NULL,
        INDEX idx_login_attempts_identifier (identifier),
        INDEX idx_login_attempts_created (created_at)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err == nil {
		ensuredLoginTables.Store(db, struct{}{})
	}
	return err
}

type rateStatus struct {
	Attempts int
	Locked   bool
	UnlockIn int
}

func checkLoginRate(db *sql.DB, identifier string) (rateStatus, error) {
	if err := ensureLoginAttempts(db); err != nil {
		return rateStatus{}, err
	}
	var attempts int
	var lockedUntil any
	if err := db.QueryRow(`SELECT COUNT(*), MAX(locked_until) FROM login_attempts
        WHERE identifier = ? AND created_at > DATE_SUB(NOW(), INTERVAL 15 MINUTE)`, identifier).Scan(&attempts, &lockedUntil); err != nil {
		return rateStatus{}, err
	}
	status := rateStatus{Attempts: attempts}
	if until, ok := parseDBTime(lockedUntil); ok && until.After(time.Now()) {
		status.Locked = true
		status.UnlockIn = int(time.Until(until).Minutes())
		if status.UnlockIn < 1 {
			status.UnlockIn = 1
		}
	}
	return status, nil
}

func recordLoginFailure(db *sql.DB, identifier string, r *http.Request) error {
	status, err := checkLoginRate(db, identifier)
	if err != nil {
		return err
	}
	var lockedUntil any
	if status.Attempts+1 >= maxLoginAttempts {
		lockedUntil = time.Now().UTC().Add(lockoutDuration)
	}
	_, err = db.Exec("INSERT INTO login_attempts (identifier, ip_address, created_at, locked_until) VALUES (?, ?, NOW(), ?)", identifier, remoteIP(r), lockedUntil)
	return err
}

func clearLoginFailures(db *sql.DB, identifier string) error {
	_, err := db.Exec("DELETE FROM login_attempts WHERE identifier = ?", identifier)
	return err
}

func respondLoginFailure(w http.ResponseWriter, r *http.Request, db *sql.DB, identifier, message string) {
	if err := recordLoginFailure(db, identifier, r); err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	status, err := checkLoginRate(db, identifier)
	if err != nil {
		respond(w, http.StatusInternalServerError, false, "登录失败，请稍后重试", nil)
		return
	}
	if status.Locked {
		respond(w, http.StatusTooManyRequests, false, rateMessage(status), nil)
		return
	}
	if status.Attempts > 0 && maxLoginAttempts-status.Attempts <= 3 {
		message += "（还可尝试 " + strconv.Itoa(maxLoginAttempts-status.Attempts) + " 次）"
	}
	respond(w, http.StatusUnauthorized, false, message, nil)
}

func rateMessage(status rateStatus) string {
	if status.UnlockIn < 1 {
		status.UnlockIn = 1
	}
	return fmt.Sprintf("登录失败次数过多，请 %d 分钟后再试", status.UnlockIn)
}

func parseDBTime(value any) (time.Time, bool) {
	switch value := value.(type) {
	case time.Time:
		return value, true
	case []byte:
		return parseDBTime(string(value))
	case string:
		for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339Nano, time.RFC3339} {
			if parsed, err := time.ParseInLocation(layout, value, apptime.Location()); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func insertLoginLog(db *sql.DB, userType string, userID int64, r *http.Request, status string) error {
	_, err := db.Exec(`INSERT INTO login_logs (user_type, user_id, ip_address, user_agent, status)
        VALUES (?, ?, ?, ?, ?)`, userType, userID, remoteIP(r), userAgent(r), status)
	return err
}

func remoteIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	value := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.Trim(value, "[]")
	if len(value) > 45 {
		return value[:45]
	}
	return value
}

func userAgent(r *http.Request) string {
	if r == nil {
		return ""
	}
	value := r.UserAgent()
	if len(value) > 255 {
		return value[:255]
	}
	return value
}
