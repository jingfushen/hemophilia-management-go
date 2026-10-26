package ai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"hemophilia-go/internal/config"
)

var (
	errStreamInterrupted = errors.New("AI stream ended before done")
	errInvalidSSE        = errors.New("invalid AI stream event")
	errProviderRedirect  = errors.New("AI provider redirect rejected")
)

const maxProviderRedirects = 3

type deepSeekClient struct {
	httpClient *http.Client
	endpoint   string
	apiKey     string
	model      string
	timeout    time.Duration
	maxTokens  int
}

type completionRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
	Stream      bool          `json:"stream,omitempty"`
}

type completionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type sseEvent struct {
	Type    string `json:"type"`
	Content string `json:"content,omitempty"`
	Message string `json:"message,omitempty"`
}

func newDeepSeekClient(cfg config.Config) *deepSeekClient {
	apiKey := strings.TrimSpace(cfg.DeepSeekAPIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	}
	baseURL := strings.TrimSpace(cfg.DeepSeekBaseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(os.Getenv("DEEPSEEK_BASE_URL"))
	}
	if baseURL == "" {
		baseURL = "https://api.deepseek.com"
	}
	model := strings.TrimSpace(cfg.DeepSeekModel)
	if model == "" {
		model = strings.TrimSpace(os.Getenv("DEEPSEEK_MODEL"))
	}
	if model == "" {
		model = "deepseek-chat"
	}
	timeout := cfg.DeepSeekTimeout
	if timeout <= 0 {
		if value := strings.TrimSpace(os.Getenv("DEEPSEEK_TIMEOUT")); value != "" {
			if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
				timeout = parsed
			}
		}
	}
	if timeout <= 0 {
		timeout = defaultOperationTimeout
	}
	maxTokens := cfg.DeepSeekMaxTokens
	if maxTokens <= 0 {
		if value := strings.TrimSpace(os.Getenv("DEEPSEEK_MAX_TOKENS")); value != "" {
			if parsed, err := parsePositiveInt(value); err == nil {
				maxTokens = parsed
			}
		}
	}
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}

	// The default transport keeps certificate and hostname verification
	// enabled. In particular, this does not set InsecureSkipVerify, even when
	// a caller changes the endpoint for a local mock in tests.
	var transport http.RoundTripper = http.DefaultTransport
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		clonedTransport := defaultTransport.Clone()
		// Preserve configured roots/proxies while explicitly retaining TLS
		// certificate and hostname verification. A process-wide transport must
		// not be able to silently turn this provider client into a plaintext
		// trust-all client.
		if defaultTransport.TLSClientConfig != nil {
			clonedTransport.TLSClientConfig = defaultTransport.TLSClientConfig.Clone()
			clonedTransport.TLSClientConfig.InsecureSkipVerify = false //nolint:gosec -- verification is required by policy.
		} else {
			clonedTransport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		transport = clonedTransport
	}
	return &deepSeekClient{
		httpClient: &http.Client{
			Transport:     transport,
			Timeout:       timeout,
			CheckRedirect: checkProviderRedirect,
		},
		// An invalid (including plaintext HTTP) provider URL becomes an
		// unavailable provider.  The endpoint is deliberately left empty so
		// complete/stream fail closed before creating a network request.
		endpoint:  completionEndpoint(baseURL),
		apiKey:    apiKey,
		model:     model,
		timeout:   timeout,
		maxTokens: maxTokens,
	}
}

func parsePositiveInt(value string) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

func completionEndpoint(base string) string {
	base = strings.TrimSpace(base)
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		!strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return ""
	}
	if parsed.Hostname() == "" {
		return ""
	}
	path := strings.TrimRight(parsed.Path, "/")
	switch {
	case strings.HasSuffix(path, "/chat/completions"):
		// Already a complete endpoint, useful for custom HTTPS proxies.
	case strings.HasSuffix(path, "/v1"):
		path += "/chat/completions"
	default:
		path += "/v1/chat/completions"
	}
	parsed.Path = path
	parsed.RawPath = ""
	return parsed.String()
}

// checkProviderRedirect is intentionally stricter than net/http's default
// redirect policy.  Provider requests carry a bearer API key; following a
// redirect to another origin could disclose it, while a redirect to HTTP
// would downgrade the request to plaintext.  Only a short same-origin HTTPS
// chain is allowed.
func checkProviderRedirect(req *http.Request, via []*http.Request) error {
	if req == nil || req.URL == nil || len(via) == 0 || via[0] == nil || via[0].URL == nil {
		return errProviderRedirect
	}
	if len(via) >= maxProviderRedirects {
		return fmt.Errorf("%w: too many redirects", errProviderRedirect)
	}
	if req.URL.User != nil || !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("%w: HTTPS is required", errProviderRedirect)
	}
	initial := via[0].URL
	if !strings.EqualFold(initial.Scheme, "https") || !sameOrigin(initial, req.URL) {
		return fmt.Errorf("%w: origin changed", errProviderRedirect)
	}
	// Keep this explicit even though the origin check above rejects the
	// redirect. It documents the credential-bearing invariant and protects
	// against future policy changes that might permit an origin redirect.
	if req.Header.Get("Authorization") != "" && !sameOrigin(initial, req.URL) {
		return fmt.Errorf("%w: authorization would cross origin", errProviderRedirect)
	}
	return nil
}

func sameOrigin(left, right *url.URL) bool {
	if left == nil || right == nil || !strings.EqualFold(left.Scheme, right.Scheme) ||
		!strings.EqualFold(left.Hostname(), right.Hostname()) {
		return false
	}
	return providerPort(left) == providerPort(right)
}

func providerPort(value *url.URL) string {
	if port := value.Port(); port != "" {
		return port
	}
	if strings.EqualFold(value.Scheme, "https") {
		return "443"
	}
	if strings.EqualFold(value.Scheme, "http") {
		return "80"
	}
	return ""
}

func (c *deepSeekClient) complete(ctx context.Context, messages []chatMessage) (string, error) {
	if c == nil || strings.TrimSpace(c.apiKey) == "" || strings.TrimSpace(c.endpoint) == "" {
		return "", errProviderConfig
	}
	payload, err := json.Marshal(completionRequest{
		Model: c.model, Messages: messages, Temperature: 0.7, MaxTokens: c.maxTokens,
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return "", fmt.Errorf("AI provider returned HTTP %d", response.StatusCode)
	}
	var decoded completionResponse
	decoder := json.NewDecoder(io.LimitReader(response.Body, 4<<20))
	if err := decoder.Decode(&decoded); err != nil {
		return "", err
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		return "", errors.New("AI provider returned no content")
	}
	return decoded.Choices[0].Message.Content, nil
}

func (c *deepSeekClient) stream(ctx context.Context, messages []chatMessage, onToken func(string) error) error {
	if c == nil || strings.TrimSpace(c.apiKey) == "" || strings.TrimSpace(c.endpoint) == "" {
		return errProviderConfig
	}
	payload, err := json.Marshal(completionRequest{
		Model: c.model, Messages: messages, Temperature: 0.7, MaxTokens: c.maxTokens, Stream: true,
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("AI provider returned HTTP %d", response.StatusCode)
	}
	return parseSSE(response.Body, onToken)
}

// parseSSE consumes an SSE byte stream without assuming network reads align
// with lines, events, or UTF-8 code points. JSON is decoded only after a full
// data event has been assembled, so a multi-byte Chinese character split over
// transport chunks remains valid.
func parseSSE(input io.Reader, onToken func(string) error) error {
	if input == nil {
		return errStreamInterrupted
	}
	reader := bufio.NewReaderSize(input, 32*1024)
	dataLines := make([]string, 0, 2)
	sawDone := false
	processEvent := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		data := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		if data == "" {
			return nil
		}
		if data == "[DONE]" {
			sawDone = true
			return nil
		}
		var event struct {
			Error   json.RawMessage `json:"error"`
			Choices []struct {
				Delta struct {
					Content json.RawMessage `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return fmt.Errorf("%w: %v", errInvalidSSE, err)
		}
		if len(event.Error) > 0 && string(event.Error) != "null" {
			return errors.New("AI provider stream returned an error")
		}
		if len(event.Choices) == 0 || len(event.Choices[0].Delta.Content) == 0 || string(event.Choices[0].Delta.Content) == "null" {
			return nil
		}
		content, err := decodeDeltaContent(event.Choices[0].Delta.Content)
		if err != nil {
			return fmt.Errorf("%w: %v", errInvalidSSE, err)
		}
		if content != "" && onToken != nil {
			if err := onToken(content); err != nil {
				return err
			}
		}
		return nil
	}

	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			switch {
			case line == "":
				if err := processEvent(); err != nil {
					return err
				}
			case strings.HasPrefix(line, ":"):
				// SSE comment/keep-alive.
			case strings.HasPrefix(line, "data:"):
				value := strings.TrimPrefix(line, "data:")
				if strings.HasPrefix(value, " ") {
					value = value[1:]
				}
				dataLines = append(dataLines, value)
			}
		}
		if sawDone {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				// A server may omit the final blank line. Process a complete
				// final event before deciding whether the stream was interrupted.
				if err := processEvent(); err != nil {
					return err
				}
				if sawDone {
					return nil
				}
				return errStreamInterrupted
			}
			return err
		}
	}
}

func decodeDeltaContent(raw json.RawMessage) (string, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}
	// Some compatible providers return content parts instead of a string.
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", err
	}
	var builder strings.Builder
	for _, part := range parts {
		if part.Type == "text" || part.Type == "" {
			builder.WriteString(part.Text)
		}
	}
	return builder.String(), nil
}

func writeSSEHeaders(w http.ResponseWriter, cfg config.Config, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && allowedOrigin(origin, cfg.CORSAllowedOrigins) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
	}
}

func allowedOrigin(origin string, configured []string) bool {
	for _, allowed := range configured {
		if strings.TrimSpace(allowed) == origin {
			return true
		}
	}
	return false
}

func writeSSE(w http.ResponseWriter, event sseEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if _, err := w.Write(append(append([]byte("data:"), payload...), '\n', '\n')); err != nil {
		return err
	}
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	return nil
}
