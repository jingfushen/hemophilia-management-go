package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSONWritesEnvelope(t *testing.T) {
	recorder := httptest.NewRecorder()
	JSON(recorder, http.StatusCreated, true, "created", map[string]string{"id": "1"})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
	if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
	}
	var got Envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !got.Success || got.Message != "created" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
}

func TestDecodeJSONRejectsTrailingDataAndOversize(t *testing.T) {
	for name, body := range map[string]string{
		"trailing": `{"name":"a"}{"name":"b"}`,
		"oversize": `{"name":"this is too long"}`,
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var payload struct {
			Name string `json:"name"`
		}
		max := int64(1024)
		if name == "oversize" {
			max = 8
		}
		if err := DecodeJSON(recorder, request, &payload, max); err == nil {
			t.Errorf("%s: DecodeJSON returned nil", name)
		}
		if name == "trailing" && recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, recorder.Code)
		}
		if name == "oversize" && recorder.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s: status = %d, want 413", name, recorder.Code)
		}
	}
}

func TestMethodsWritesAllow(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	handler := Methods(http.MethodGet, http.MethodHead)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
	if recorder.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("allow = %q", recorder.Header().Get("Allow"))
	}
}
