package ai

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/config"
)

func TestRegisterRequiresBearerForEveryAlias(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, nil, nil, config.Config{})
	for _, path := range []string{
		"/api/get_patient_ai_data.php",
		"/血友病专用AI/api/send_ai_message_stream.php",
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		mux.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusMethodNotAllowed && recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d", path, recorder.Code)
		}
	}
	// The get route is valid for GET and reaches authentication. The stream
	// alias was deliberately requested as GET to verify method handling first.
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/get_patient_ai_data.php", nil)
	mux.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("get without bearer status = %d", recorder.Code)
	}
}

func TestEveryAIEndpointRejectsDoctorAndAdminTokens(t *testing.T) {
	tokens := auth.NewTokenManager("ai-role-test-secret", time.Hour)
	mux := http.NewServeMux()
	Register(mux, nil, tokens, config.Config{})

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "get patient data", method: http.MethodGet, path: "/api/get_patient_ai_data.php"},
		{name: "nonstream chat", method: http.MethodPost, path: "/api/send_ai_message.php", body: `{"message":"hello"}`},
		{name: "stream chat", method: http.MethodPost, path: "/api/send_ai_message_stream.php", body: `{"message":"hello"}`},
	}
	for _, role := range []string{"doctor", "admin"} {
		token, _, err := tokens.Issue(42, role)
		if err != nil {
			t.Fatalf("issue %s token: %v", role, err)
		}
		for _, test := range tests {
			t.Run(role+"/"+test.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
				request.Header.Set("Authorization", "Bearer "+token)
				if test.body != "" {
					request.Header.Set("Content-Type", "application/json")
				}
				mux.ServeHTTP(recorder, request)
				if recorder.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusForbidden, recorder.Body.String())
				}
			})
		}
	}
}

func TestPatientTokenPassesRoleGateBeforePatientLookup(t *testing.T) {
	tokens := auth.NewTokenManager("ai-role-test-secret", time.Hour)
	token, _, err := tokens.Issue(42, "patient")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, nil, tokens, config.Config{})
	request := httptest.NewRequest(http.MethodGet, "/api/get_patient_ai_data.php", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	// A patient token is allowed through authentication; the nil DB is what
	// prevents this isolated test from loading clinical data.
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("patient status = %d, want %d; body = %s", recorder.Code, http.StatusInternalServerError, recorder.Body.String())
	}
}

func TestValidateChatRequestLimitsHistoryAndUnicodeMessage(t *testing.T) {
	h := &handler{limits: limits{messageChars: 2, historyItems: 1, historyItemChars: 4}}
	if err := h.validateChatRequest(chatRequest{Message: "你好"}); err != nil {
		t.Fatalf("valid Unicode message rejected: %v", err)
	}
	if err := h.validateChatRequest(chatRequest{Message: "你好啊"}); err == nil {
		t.Fatal("overlong Unicode message accepted")
	}
	if err := h.validateChatRequest(chatRequest{Message: "ok", ConversationHistory: []chatMessage{
		{Role: "user", Content: "one"}, {Role: "assistant", Content: "two"},
	}}); err == nil {
		t.Fatal("overlong history accepted")
	}
	if err := h.validateChatRequest(chatRequest{Message: "ok", ConversationHistory: []chatMessage{{Role: "system", Content: "no"}}}); err == nil {
		t.Fatal("client supplied system history accepted")
	}
}

func TestWriteSSEUsesStableDataEventsAndEscapesJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeSSEHeaders(recorder, config.Config{}, httptest.NewRequest(http.MethodGet, "/", nil))
	if err := writeSSE(recorder, sseEvent{Type: "token", Content: "你好\n"}); err != nil {
		t.Fatalf("write token event: %v", err)
	}
	if err := writeSSE(recorder, sseEvent{Type: "done"}); err != nil {
		t.Fatalf("write done event: %v", err)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("content type = %q", got)
	}
	lines := strings.Split(recorder.Body.String(), "\n\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "data:{") || !strings.HasPrefix(lines[1], "data:{") {
		t.Fatalf("unexpected SSE wire format = %q", recorder.Body.String())
	}
	var first sseEvent
	if err := json.Unmarshal([]byte(strings.TrimPrefix(lines[0], "data:")), &first); err != nil {
		t.Fatalf("decode token event: %v", err)
	}
	if first.Type != "token" || first.Content != "你好\n" {
		t.Fatalf("token event = %+v", first)
	}
}

func TestCurrentActivityUsesBaselineWhenRecordIsInvalid(t *testing.T) {
	halfLife := 12.0
	latest := &InjectionRecord{InjectionTime: "not-a-time", PostActivity: 80}
	if got := currentActivity(5, &halfLife, latest, time.Now()); got != 5 {
		t.Fatalf("invalid timestamp activity = %v, want baseline", got)
	}
}
