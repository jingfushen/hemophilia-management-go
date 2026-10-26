// Package ai implements the legacy hemophilia AI HTTP endpoints.
//
// The handlers deliberately rebuild patient context from the authenticated
// principal and the database.  Request fields such as patient_id and
// patient_data are accepted by old clients for compatibility, but are never
// used as an identity or as clinical context.
package ai

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/config"
	"hemophilia-go/internal/httpx"
)

const (
	defaultMessageLimit     = 16 * 1024 // Unicode code points
	defaultHistoryLimit     = 50
	defaultHistoryItemLimit = 16 * 1024
	defaultBodyLimit        = 1 << 20
	defaultMaxTokens        = 2048
	defaultOperationTimeout = 60 * time.Second
)

var (
	errPatientNotFound       = errors.New("patient not found")
	errDatabaseNotConfigured = errors.New("AI database is not configured")
	errProviderConfig        = errors.New("AI provider is not configured")
)

// PatientAIData is the context returned by get_patient_ai_data.php and used
// to construct the provider system message. Pointer fields retain the legacy
// API's null values for optional patient attributes.
type PatientAIData struct {
	PatientID        int64            `json:"patient_id"`
	PatientName      string           `json:"patient_name"`
	Weight           *float64         `json:"weight"`
	HemophiliaType   *string          `json:"hemophilia_type"`
	HalfLife         *float64         `json:"half_life"`
	BaselineActivity float64          `json:"baseline_activity"`
	RecoveryRate     *float64         `json:"recovery_rate"`
	Inhibitor        int64            `json:"inhibitor"`
	CurrentActivity  float64          `json:"current_activity"`
	LatestInjection  *InjectionRecord `json:"latest_injection"`
	SystemPrompt     string           `json:"system_prompt"`
}

// InjectionRecord is the most recent factor record associated with a patient.
type InjectionRecord struct {
	InjectionTime string  `json:"injection_time"`
	Dosage        float64 `json:"dosage"`
	FactorType    string  `json:"factor_type"`
	PostActivity  float64 `json:"post_activity"`
	InjectionSite *string `json:"injection_site"`
	Notes         *string `json:"notes"`
	BleedingSite  *string `json:"bleeding_site"`
	BleedingSide  *string `json:"bleeding_side"`
}

type chatRequest struct {
	Message             string        `json:"message"`
	ConversationHistory []chatMessage `json:"conversation_history"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type handler struct {
	db     *sql.DB
	tokens *auth.TokenManager
	cfg    config.Config
	limits limits
	client *deepSeekClient
}

type limits struct {
	messageChars     int
	historyItems     int
	historyItemChars int
	bodyBytes        int64
	operationTimeout time.Duration
}

// Register installs both the root API paths and the Chinese module paths
// used by the copied PHP application. It intentionally registers aliases
// without the .php suffix too, which helps clients migrate incrementally.
func Register(mux *http.ServeMux, db *sql.DB, tokens *auth.TokenManager, cfg config.Config) {
	if mux == nil {
		return
	}
	h := newHandler(db, tokens, cfg)
	paths := map[string]http.Handler{
		"/api/get_patient_ai_data.php":            httpx.Method(http.MethodGet, http.HandlerFunc(h.getPatientAIData)),
		"/api/send_ai_message.php":                httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessage)),
		"/api/send_ai_message_stream.php":         httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessageStream)),
		"/api/get_patient_ai_data":                httpx.Method(http.MethodGet, http.HandlerFunc(h.getPatientAIData)),
		"/api/send_ai_message":                    httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessage)),
		"/api/send_ai_message_stream":             httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessageStream)),
		"/血友病专用AI/api/get_patient_ai_data.php":    httpx.Method(http.MethodGet, http.HandlerFunc(h.getPatientAIData)),
		"/血友病专用AI/api/send_ai_message.php":        httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessage)),
		"/血友病专用AI/api/send_ai_message_stream.php": httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessageStream)),
		"/血友病专用AI/api/get_patient_ai_data":        httpx.Method(http.MethodGet, http.HandlerFunc(h.getPatientAIData)),
		"/血友病专用AI/api/send_ai_message":            httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessage)),
		"/血友病专用AI/api/send_ai_message_stream":     httpx.Method(http.MethodPost, http.HandlerFunc(h.sendAIMessageStream)),
	}
	for path, route := range paths {
		mux.Handle(path, route)
	}
}

func newHandler(db *sql.DB, tokens *auth.TokenManager, cfg config.Config) *handler {
	return &handler{
		db: db, tokens: tokens, cfg: cfg,
		limits: loadLimits(cfg),
		client: newDeepSeekClient(cfg),
	}
}

func (h *handler) authenticate(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	if h.tokens == nil {
		httpx.JSON(w, http.StatusUnauthorized, false, "未授权", nil)
		return auth.Principal{}, false
	}
	principal, err := h.tokens.Authenticate(r)
	if err != nil || principal.UserID <= 0 {
		// Do not include token-manager details: they could disclose signing or
		// expiry information and are not useful to an API client.
		httpx.JSON(w, http.StatusUnauthorized, false, "未授权", nil)
		return auth.Principal{}, false
	}
	// AI context and conversations contain sensitive clinical data.  A valid
	// bearer token is not sufficient here: doctors and administrators must not
	// use these patient-only endpoints (or make the handler look up their user
	// IDs in the patients table).
	if principal.Role != "patient" {
		httpx.JSON(w, http.StatusForbidden, false, "禁止访问", nil)
		return auth.Principal{}, false
	}
	return principal, true
}

func (h *handler) getPatientAIData(w http.ResponseWriter, r *http.Request) {
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	ctx, cancel := h.operationContext(r.Context())
	defer cancel()
	data, err := h.loadPatientContext(ctx, principal.UserID)
	if err != nil {
		httpx.JSON(w, patientErrorStatus(err), false, patientErrorMessage(err), nil)
		return
	}
	httpx.JSON(w, http.StatusOK, true, "获取成功", data)
}

func (h *handler) sendAIMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	var request chatRequest
	if err := httpx.DecodeJSON(w, r, &request, h.limits.bodyBytes); err != nil {
		return
	}
	if err := h.validateChatRequest(request); err != nil {
		httpx.JSON(w, http.StatusBadRequest, false, err.Error(), nil)
		return
	}
	ctx, cancel := h.operationContext(r.Context())
	defer cancel()
	patient, err := h.loadPatientContext(ctx, principal.UserID)
	if err != nil {
		httpx.JSON(w, patientErrorStatus(err), false, patientErrorMessage(err), nil)
		return
	}
	messages := buildMessages(patient, request)
	reply, err := h.client.complete(ctx, messages)
	if err != nil {
		httpx.JSON(w, providerErrorStatus(err), false, providerErrorMessage(err), nil)
		return
	}
	httpx.JSON(w, http.StatusOK, true, "AI响应成功", map[string]string{"reply": reply})
}

func (h *handler) sendAIMessageStream(w http.ResponseWriter, r *http.Request) {
	principal, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	var request chatRequest
	if err := httpx.DecodeJSON(w, r, &request, h.limits.bodyBytes); err != nil {
		return
	}
	if err := h.validateChatRequest(request); err != nil {
		httpx.JSON(w, http.StatusBadRequest, false, err.Error(), nil)
		return
	}
	ctx, cancel := h.operationContext(r.Context())
	defer cancel()
	patient, err := h.loadPatientContext(ctx, principal.UserID)
	if err != nil {
		writeSSEHeaders(w, h.cfg, r)
		_ = writeSSE(w, sseEvent{Type: "error", Message: patientErrorMessage(err)})
		return
	}

	writeSSEHeaders(w, h.cfg, r)
	messages := buildMessages(patient, request)
	err = h.client.stream(ctx, messages, func(token string) error {
		return writeSSE(w, sseEvent{Type: "token", Content: token})
	})
	if err != nil {
		// Once SSE headers have been sent, an HTTP status cannot communicate an
		// upstream failure. The terminal error event is the stable contract.
		if r.Context().Err() == nil {
			_ = writeSSE(w, sseEvent{Type: "error", Message: providerErrorMessage(err)})
		}
		return
	}
	_ = writeSSE(w, sseEvent{Type: "done"})
}

func (h *handler) operationContext(parent context.Context) (context.Context, context.CancelFunc) {
	if h.limits.operationTimeout <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, h.limits.operationTimeout)
}

func (h *handler) validateChatRequest(request chatRequest) error {
	request.Message = strings.TrimSpace(request.Message)
	if request.Message == "" {
		return errors.New("消息内容不能为空")
	}
	if utf8.RuneCountInString(request.Message) > h.limits.messageChars {
		return fmt.Errorf("消息内容不能超过 %d 个字符", h.limits.messageChars)
	}
	if len(request.ConversationHistory) > h.limits.historyItems {
		return fmt.Errorf("对话历史不能超过 %d 条", h.limits.historyItems)
	}
	for _, message := range request.ConversationHistory {
		if message.Role != "user" && message.Role != "assistant" {
			return errors.New("对话历史角色无效")
		}
		if strings.TrimSpace(message.Content) == "" {
			return errors.New("对话历史内容不能为空")
		}
		if utf8.RuneCountInString(message.Content) > h.limits.historyItemChars {
			return fmt.Errorf("对话历史单条消息不能超过 %d 个字符", h.limits.historyItemChars)
		}
	}
	return nil
}

func buildMessages(patient PatientAIData, request chatRequest) []chatMessage {
	messages := make([]chatMessage, 0, len(request.ConversationHistory)+2)
	messages = append(messages, chatMessage{Role: "system", Content: buildSystemMessage(patient)})
	for _, message := range request.ConversationHistory {
		// validateChatRequest has already excluded system messages. Keeping the
		// check here makes this helper safe when used by package-level tests.
		if message.Role == "user" || message.Role == "assistant" {
			messages = append(messages, message)
		}
	}
	messages = append(messages, chatMessage{Role: "user", Content: strings.TrimSpace(request.Message)})
	return messages
}

func buildSystemMessage(patient PatientAIData) string {
	var b strings.Builder
	if patient.SystemPrompt != "" {
		b.WriteString(patient.SystemPrompt)
		b.WriteString("\n\n")
	}
	b.WriteString("【患者数据】\n")
	fmt.Fprintf(&b, "- 姓名: %s\n", patient.PatientName)
	if patient.Weight != nil {
		fmt.Fprintf(&b, "- 体重: %g kg\n", *patient.Weight)
	} else {
		b.WriteString("- 体重: 未知 kg\n")
	}
	if patient.HemophiliaType != nil && strings.TrimSpace(*patient.HemophiliaType) != "" {
		fmt.Fprintf(&b, "- 血友病类型: 血友病%s\n", *patient.HemophiliaType)
	} else {
		b.WriteString("- 血友病类型: 未知\n")
	}
	if patient.HalfLife != nil {
		fmt.Fprintf(&b, "- 半衰期: %g 小时\n", *patient.HalfLife)
	} else {
		b.WriteString("- 半衰期: 未知 小时\n")
	}
	fmt.Fprintf(&b, "- 基础活性: %g%%\n- 当前活性: %g%%\n", patient.BaselineActivity, patient.CurrentActivity)
	if patient.RecoveryRate != nil {
		fmt.Fprintf(&b, "- 回收率: %g%%\n", *patient.RecoveryRate)
	} else {
		b.WriteString("- 回收率: 未知%\n")
	}
	if patient.Inhibitor != 0 {
		b.WriteString("- 抗体: 有\n")
	} else {
		b.WriteString("- 抗体: 无\n")
	}
	if injection := patient.LatestInjection; injection != nil {
		b.WriteString("\n【最近一次注射记录】\n")
		fmt.Fprintf(&b, "- 注射时间: %s\n", injection.InjectionTime)
		if injection.InjectionSite != nil {
			fmt.Fprintf(&b, "- 注射原因: %s\n", *injection.InjectionSite)
		} else {
			b.WriteString("- 注射原因: 未知\n")
		}
		fmt.Fprintf(&b, "- 因子类型: F%s\n- 注射剂量: %g IU\n- 注射后活性: %g%%\n", injection.FactorType, injection.Dosage, injection.PostActivity)
		if injection.BleedingSite != nil && strings.TrimSpace(*injection.BleedingSite) != "" {
			b.WriteString("- 出血部位: " + *injection.BleedingSite)
			if injection.BleedingSide != nil && strings.TrimSpace(*injection.BleedingSide) != "" {
				b.WriteString("（" + *injection.BleedingSide + "侧）")
			}
			b.WriteByte('\n')
		}
		if injection.Notes != nil && strings.TrimSpace(*injection.Notes) != "" {
			b.WriteString("- 备注: " + *injection.Notes + "\n")
		}
	}
	return b.String()
}

func (h *handler) loadPatientContext(ctx context.Context, patientID int64) (PatientAIData, error) {
	if h.db == nil {
		return PatientAIData{}, errDatabaseNotConfigured
	}
	if patientID <= 0 {
		return PatientAIData{}, errPatientNotFound
	}
	var (
		rawID, rawName, rawWeight, rawHemophiliaType, rawHalfLife any
		rawBaseline, rawRecovery, rawInhibitor                    any
	)
	err := h.db.QueryRowContext(ctx, `
		SELECT id, name, weight, hemophilia_type, half_life,
		       baseline_activity, recovery_rate, inhibitor
		FROM patients WHERE id = ?`, patientID).Scan(
		&rawID, &rawName, &rawWeight, &rawHemophiliaType, &rawHalfLife,
		&rawBaseline, &rawRecovery, &rawInhibitor)
	if errors.Is(err, sql.ErrNoRows) {
		return PatientAIData{}, errPatientNotFound
	}
	if err != nil {
		return PatientAIData{}, err
	}
	id, ok := dbInt64(rawID)
	if !ok || id <= 0 {
		return PatientAIData{}, errPatientNotFound
	}

	data := PatientAIData{
		PatientID:        id,
		PatientName:      dbString(rawName),
		Weight:           dbFloatPtr(rawWeight),
		HemophiliaType:   dbTextPtr(rawHemophiliaType),
		HalfLife:         dbFloatPtr(rawHalfLife),
		BaselineActivity: dbFloat(rawBaseline),
		RecoveryRate:     dbFloatPtr(rawRecovery),
		Inhibitor:        dbInt64OrZero(rawInhibitor),
	}
	data.LatestInjection, err = h.loadLatestInjection(ctx, patientID)
	if err != nil {
		return PatientAIData{}, err
	}
	data.CurrentActivity = currentActivity(data.BaselineActivity, data.HalfLife, data.LatestInjection, time.Now().UTC())
	data.SystemPrompt = loadSystemPrompt(h.cfg)
	return data, nil
}

func (h *handler) loadLatestInjection(ctx context.Context, patientID int64) (*InjectionRecord, error) {
	if h.db == nil {
		return nil, nil
	}
	var rawInjectionTime, rawPostActivity, rawDosage, rawFactorType any
	var rawSite, rawNotes, rawBleedingSite, rawBleedingSide any
	err := h.db.QueryRowContext(ctx, `
		SELECT injection_time, post_injection_activity, injection_dosage, factor_type,
		       injection_site, notes, bleeding_site, bleeding_side
		FROM injection_records
		WHERE patient_id = ?
		ORDER BY injection_time DESC
		LIMIT 1`, patientID).Scan(
		&rawInjectionTime, &rawPostActivity, &rawDosage, &rawFactorType,
		&rawSite, &rawNotes, &rawBleedingSite, &rawBleedingSide)
	if err != nil {
		// A patient without an injection is a normal state. Other database
		// errors must fail closed rather than sending an incomplete clinical
		// context to the provider.
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &InjectionRecord{
		InjectionTime: dbString(rawInjectionTime),
		Dosage:        dbFloat(rawDosage),
		FactorType:    dbString(rawFactorType),
		PostActivity:  dbFloat(rawPostActivity),
		InjectionSite: dbTextPtr(rawSite),
		Notes:         dbTextPtr(rawNotes),
		BleedingSite:  dbTextPtr(rawBleedingSite),
		BleedingSide:  dbTextPtr(rawBleedingSide),
	}, nil
}

func dbString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format("2006-01-02 15:04:05")
	default:
		return fmt.Sprint(value)
	}
}

func dbTextPtr(value any) *string {
	text := strings.TrimSpace(dbString(value))
	if text == "" {
		return nil
	}
	result := dbString(value)
	return &result
}

func dbFloatPtr(value any) *float64 {
	if value == nil {
		return nil
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(dbString(value)), 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return nil
	}
	return &parsed
}

func dbFloat(value any) float64 {
	if parsed := dbFloatPtr(value); parsed != nil {
		return *parsed
	}
	return 0
}

func dbInt64(value any) (int64, bool) {
	if value == nil {
		return 0, false
	}
	if typed, ok := value.(int64); ok {
		return typed, true
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(dbString(value)), 10, 64)
	if err != nil {
		asFloat, floatErr := strconv.ParseFloat(strings.TrimSpace(dbString(value)), 64)
		if floatErr != nil || math.Trunc(asFloat) != asFloat || asFloat < -9223372036854775808.0 || asFloat >= 9223372036854775808.0 {
			return 0, false
		}
		return int64(asFloat), true
	}
	return parsed, true
}

func dbInt64OrZero(value any) int64 {
	parsed, ok := dbInt64(value)
	if !ok {
		return 0
	}
	return parsed
}

func currentActivity(baseline float64, halfLife *float64, latest *InjectionRecord, now time.Time) float64 {
	if baseline < 0 || math.IsNaN(baseline) || math.IsInf(baseline, 0) {
		baseline = 0
	}
	if halfLife == nil || *halfLife <= 0 || math.IsNaN(*halfLife) || math.IsInf(*halfLife, 0) || latest == nil || latest.PostActivity <= 0 {
		return roundTwo(baseline)
	}
	when, err := parseInjectionTime(latest.InjectionTime)
	if err != nil {
		return roundTwo(baseline)
	}
	hours := now.Sub(when).Hours()
	if hours < 0 {
		hours = 0
	}
	calculated := latest.PostActivity / math.Pow(2, hours/(*halfLife))
	if math.IsNaN(calculated) || math.IsInf(calculated, 0) {
		return roundTwo(baseline)
	}
	if calculated < baseline {
		calculated = baseline
	}
	return roundTwo(calculated)
}

func roundTwo(value float64) float64 { return math.Round(value*100) / 100 }

func parseInjectionTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		"2006-01-02 15:04:05", time.RFC3339Nano, time.RFC3339,
		"2006-01-02 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, value, apptime.Location()); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("invalid injection time")
}

func loadSystemPrompt(cfg config.Config) string {
	path := ""
	for _, key := range []string{"AI_PROMPT_PATH", "AI_SYSTEM_PROMPT_PATH", "DEEPSEEK_PROMPT_PATH", "DEEPSEEK_SYSTEM_PROMPT_PATH", "SYSTEM_PROMPT_PATH", "PROMPT_PATH"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			path = value
			break
		}
	}
	paths := make([]string, 0, 4)
	if path != "" {
		paths = append(paths, path)
	} else {
		root := strings.TrimSpace(cfg.StaticRoot)
		if root != "" {
			paths = append(paths,
				filepath.Join(root, "血友病专用AI", "内科指南.txt"),
				filepath.Join(root, "内科指南.txt"),
			)
		} else {
			paths = append(paths, filepath.Join("血友病专用AI", "内科指南.txt"))
		}
	}
	for _, candidate := range paths {
		content, err := os.ReadFile(candidate)
		if err == nil {
			return string(content)
		}
	}
	return ""
}

func loadLimits(cfg config.Config) limits {
	result := limits{
		messageChars:     defaultMessageLimit,
		historyItems:     defaultHistoryLimit,
		historyItemChars: defaultHistoryItemLimit,
		bodyBytes:        defaultBodyLimit,
		operationTimeout: cfg.DeepSeekTimeout,
	}
	if result.operationTimeout <= 0 {
		result.operationTimeout = defaultOperationTimeout
	}
	readPositiveInt := func(keys []string, fallback int) int {
		for _, key := range keys {
			if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
				if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
					return parsed
				}
			}
		}
		return fallback
	}
	result.messageChars = readPositiveInt([]string{"AI_MESSAGE_MAX_CHARS", "AI_MAX_MESSAGE_LENGTH", "DEEPSEEK_MAX_MESSAGE_CHARS"}, result.messageChars)
	result.historyItems = readPositiveInt([]string{"AI_HISTORY_MAX_ITEMS", "AI_MAX_HISTORY", "DEEPSEEK_MAX_HISTORY"}, result.historyItems)
	result.historyItemChars = readPositiveInt([]string{"AI_HISTORY_MAX_CHARS", "AI_MAX_HISTORY_MESSAGE_LENGTH"}, result.historyItemChars)
	if raw := strings.TrimSpace(os.Getenv("AI_BODY_MAX_BYTES")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			result.bodyBytes = parsed
		}
	}
	if raw := strings.TrimSpace(os.Getenv("AI_TIMEOUT")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			result.operationTimeout = parsed
		}
	}
	return result
}

func patientErrorStatus(err error) int {
	if errors.Is(err, errPatientNotFound) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

func patientErrorMessage(err error) string {
	if errors.Is(err, errPatientNotFound) {
		return "患者不存在"
	}
	return "获取患者数据失败"
}

func providerErrorStatus(err error) int {
	if errors.Is(err, errProviderConfig) {
		return http.StatusServiceUnavailable
	}
	return http.StatusBadGateway
}

func providerErrorMessage(err error) string {
	if errors.Is(err, errProviderConfig) {
		return "AI服务暂未配置"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "AI服务请求超时"
	}
	if errors.Is(err, context.Canceled) {
		return "AI服务请求已取消"
	}
	return "AI服务暂时不可用"
}
