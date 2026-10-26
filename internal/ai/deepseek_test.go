package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hemophilia-go/internal/config"
)

func TestDeepSeekCompleteUsesConfiguredEndpointAndReturnsReply(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("DEEPSEEK_BASE_URL", "")
	t.Setenv("DEEPSEEK_MODEL", "")
	var got completionRequest
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatalf("authorization header was not configured")
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"你好，回答已生成"}}]}`)
	}))
	defer provider.Close()

	client := newDeepSeekTestClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
		DeepSeekModel:   "deepseek-chat",
		DeepSeekTimeout: time.Second,
	}, provider)
	reply, err := client.complete(context.Background(), []chatMessage{{Role: "user", Content: "你好"}})
	if err != nil {
		t.Fatalf("complete() error = %v", err)
	}
	if reply != "你好，回答已生成" {
		t.Fatalf("reply = %q", reply)
	}
	if got.Stream || got.Model != "deepseek-chat" || len(got.Messages) != 1 {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestDeepSeekStreamParsesCRLFChunkedUTF8AndDone(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("DEEPSEEK_BASE_URL", "")
	t.Setenv("DEEPSEEK_MODEL", "")
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		// These writes intentionally split event boundaries and arbitrary
		// UTF-8 bytes. The parser must wait for the complete line before
		// decoding JSON, rather than converting each network chunk to text.
		wire := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\r\n\r\n" +
			"data:{\"choices\":[{\"delta\":{\"content\":\"，世界\"}}]}\r\n\r\n" +
			"data: [DONE]\r\n\r\n")
		for offset := 0; offset < len(wire); offset += 7 {
			end := offset + 7
			if end > len(wire) {
				end = len(wire)
			}
			_, _ = w.Write(wire[offset:end])
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer provider.Close()

	client := newDeepSeekTestClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
		DeepSeekTimeout: time.Second,
	}, provider)
	var tokens []string
	err := client.stream(context.Background(), []chatMessage{{Role: "user", Content: "请回答"}}, func(token string) error {
		tokens = append(tokens, token)
		return nil
	})
	if err != nil {
		t.Fatalf("stream() error = %v", err)
	}
	if got := strings.Join(tokens, ""); got != "你好，世界" {
		t.Fatalf("tokens = %q", got)
	}
}

func TestParseSSERejectsInterruptedStreamAndHandlesFinalEventWithoutBlankLine(t *testing.T) {
	if err := parseSSE(strings.NewReader("data: [DONE]"), nil); err != nil {
		t.Fatalf("final DONE event returned error: %v", err)
	}
	if err := parseSSE(strings.NewReader("data: {\"choices\":[]}"), nil); err != errStreamInterrupted {
		t.Fatalf("interrupted stream error = %v, want %v", err, errStreamInterrupted)
	}
}

func TestDeepSeekStreamRejectsNon2xxWithoutForwardingBody(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("DEEPSEEK_BASE_URL", "")
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"secret upstream detail"}}`)
	}))
	defer provider.Close()
	client := newDeepSeekTestClient(config.Config{DeepSeekAPIKey: "test-key", DeepSeekBaseURL: provider.URL}, provider)
	err := client.stream(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unexpected non-2xx error = %v", err)
	}
}

// newDeepSeekTestClient explicitly injects the httptest TLS transport. The
// production constructor keeps certificate verification and HTTPS-only URL
// validation enabled; tests must opt in to this local certificate transport.
func newDeepSeekTestClient(cfg config.Config, provider *httptest.Server) *deepSeekClient {
	client := newDeepSeekClient(cfg)
	client.httpClient.Transport = provider.Client().Transport
	return client
}

func TestDeepSeekRejectsPlainHTTPProviderURL(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	defer provider.Close()

	client := newDeepSeekClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
	})
	if client.endpoint != "" {
		t.Fatalf("plaintext provider endpoint = %q, want rejected", client.endpoint)
	}
	if _, err := client.complete(context.Background(), nil); !errors.Is(err, errProviderConfig) {
		t.Fatalf("complete() error = %v, want provider configuration error", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("plaintext provider received %d requests", got)
	}
}

func TestDeepSeekRedirectRejectsDowngradeToHTTP(t *testing.T) {
	var downgradeCalls atomic.Int32
	downgrade := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		downgradeCalls.Add(1)
	}))
	defer downgrade.Close()

	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", downgrade.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer provider.Close()
	client := newDeepSeekTestClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
	}, provider)
	if _, err := client.complete(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "redirect rejected") {
		t.Fatalf("complete() error = %v, want redirect rejection", err)
	}
	if got := downgradeCalls.Load(); got != 0 {
		t.Fatalf("HTTP downgrade target received %d requests", got)
	}
}

func TestDeepSeekRedirectRejectsCrossOriginBeforeSendingAuthorization(t *testing.T) {
	var crossOriginCalls atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		crossOriginCalls.Add(1)
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("cross-origin target received Authorization = %q", got)
		}
	}))
	defer other.Close()

	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", other.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer provider.Close()
	client := newDeepSeekTestClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
	}, provider)
	if _, err := client.complete(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "redirect rejected") {
		t.Fatalf("complete() error = %v, want redirect rejection", err)
	}
	if got := crossOriginCalls.Load(); got != 0 {
		t.Fatalf("cross-origin target received %d requests", got)
	}
}

func TestDeepSeekRedirectLimitIsBounded(t *testing.T) {
	var redirects atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirects.Add(1)
		w.Header().Set("Location", providerURL(r))
		w.WriteHeader(http.StatusFound)
	}))
	defer provider.Close()
	client := newDeepSeekTestClient(config.Config{
		DeepSeekAPIKey:  "test-key",
		DeepSeekBaseURL: provider.URL,
	}, provider)
	if _, err := client.complete(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("complete() error = %v, want redirect limit error", err)
	}
	if got := redirects.Load(); got > maxProviderRedirects {
		t.Fatalf("provider handled %d redirects, want at most %d", got, maxProviderRedirects)
	}
}

func providerURL(r *http.Request) string {
	return "https://" + r.Host + r.URL.RequestURI()
}
