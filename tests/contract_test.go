package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hemophilia-go/internal/admin"
	"hemophilia-go/internal/ai"
	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/config"
	"hemophilia-go/internal/dicom"
	"hemophilia-go/internal/injections"
	"hemophilia-go/internal/messages"
	"hemophilia-go/internal/server"
)

// newApplication builds the same route composition used by cmd/server, but
// leaves the database nil so authentication, routing, CORS, and filesystem
// boundaries can be tested without a live MySQL service.
func newApplication(t *testing.T, cfg config.Config) *server.Server {
	t.Helper()
	if cfg.StaticRoot == "" {
		cfg.StaticRoot = t.TempDir()
	}
	if cfg.UploadRoot == "" {
		cfg.UploadRoot = t.TempDir()
	}
	tokens := auth.NewTokenManager("contract-test-secret", time.Hour)
	registrars := []server.Registrar{
		server.RegistrarFunc(func(mux *http.ServeMux) {
			auth.Register(mux, nil, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			messages.Register(mux, nil, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			injections.Register(mux, nil, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			dicom.Register(mux, nil, tokens, cfg.UploadRoot, cfg.UploadMaxBytes, cfg.UploadTimeout)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			ai.Register(mux, nil, tokens, cfg)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			admin.Register(mux, nil, tokens)
		}),
	}
	return server.NewWithOptions(cfg, server.Options{Registrars: registrars})
}

func TestProtectedLegacyRoutesRequireBearer(t *testing.T) {
	app := newApplication(t, config.Config{StaticRoot: t.TempDir(), UploadRoot: t.TempDir()})
	cases := []struct {
		name string
		path string
	}{
		{name: "patient profile", path: "/api/get_patient_info.php?patient_id=42"},
		{name: "patient messages", path: "/api/get_patient_messages.php?patient_id=42"},
		{name: "doctor messages", path: "/医生查看留言/api/get_messages.php"},
		{name: "injection records", path: "/api/get_injection_records.php"},
		{name: "dicom records", path: "/api/get_patient_dicom.php"},
		{name: "dicom download", path: "/api/dicom-download.php?id=1"},
		{name: "AI context", path: "/api/get_patient_ai_data.php"},
		{name: "admin patients", path: "/管理员/api/patients.php?action=list"},
		{name: "doctor records", path: "/医生管理系统/api/records.php?action=list"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, req)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated %s returned %d, want 401; body=%s", tc.path, response.Code, response.Body.String())
			}
		})
	}
}

func TestProtectedRouteRejectsTamperedAndExpiredBearerTokens(t *testing.T) {
	app := newApplication(t, config.Config{StaticRoot: t.TempDir(), UploadRoot: t.TempDir()})
	tokens := auth.NewTokenManager("contract-test-secret", time.Hour)
	valid, _, err := tokens.Issue(42, "patient")
	if err != nil {
		t.Fatal(err)
	}
	tamperedSuffix := byte('A')
	if valid[len(valid)-1] == tamperedSuffix {
		tamperedSuffix = 'B'
	}
	tampered := valid[:len(valid)-1] + string(tamperedSuffix)

	// Token claims use second-resolution expiry for legacy compatibility.  A
	// one-millisecond TTL can therefore still encode the current Unix second;
	// wait past a full second so this black-box check is deterministic.
	expiredManager := auth.NewTokenManager("contract-test-secret", time.Second)
	expired, _, err := expiredManager.Issue(42, "patient")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	for _, tc := range []struct {
		name  string
		token string
	}{
		{name: "tampered signature", token: tampered},
		{name: "expired claims", token: expired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/get_injection_records.php", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, req)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("%s token returned %d, want 401; body=%s", tc.name, response.Code, response.Body.String())
			}
		})
	}
}

func TestUploadsAreNotPubliclyServed(t *testing.T) {
	staticRoot := t.TempDir()
	uploadRoot := t.TempDir()
	secretPath := filepath.Join(uploadRoot, "private.dcm")
	secret := []byte("private upload must not be served by the static file handler")
	if err := os.WriteFile(secretPath, secret, 0o600); err != nil {
		t.Fatal(err)
	}
	app := newApplication(t, config.Config{StaticRoot: staticRoot, UploadRoot: uploadRoot})
	response := httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/uploads/private.dcm", nil))
	if response.Code == http.StatusOK || strings.Contains(response.Body.String(), string(secret)) {
		t.Fatalf("private upload was publicly served: status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestDICOMSafePathRejectsTraversalAndAcceptsContainedPath(t *testing.T) {
	root := t.TempDir()
	inside, err := dicom.SafePath(root, "patient_42", "objects", "image.dcm")
	if err != nil {
		t.Fatalf("contained DICOM path rejected: %v", err)
	}
	if rel, err := filepath.Rel(root, inside); err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		t.Fatalf("contained path escaped upload root: %q (err=%v)", rel, err)
	}

	for _, parts := range [][]string{
		{"..", "secret.dcm"},
		{"patient_42", "..", "secret.dcm"},
		{"patient_42/../../secret.dcm"},
		{"patient_42\\..\\secret.dcm"},
		{"C:\\secret.dcm"},
		{"\\\\server\\share\\secret.dcm"},
		{"patient_42", "object:stream"},
	} {
		if _, err := dicom.SafePath(root, parts...); err == nil {
			t.Errorf("SafePath(%q) accepted traversal or absolute path", parts)
		}
	}
}

func TestDICOMRangeParserRejectsUnsafeRanges(t *testing.T) {
	for _, tc := range []struct {
		header     string
		start, end int64
	}{
		{header: "bytes=10-19", start: 10, end: 19},
		{header: "bytes=10-", start: 10, end: 99},
		{header: "bytes=-10", start: 90, end: 99},
		{header: "bytes=-1000", start: 0, end: 99},
	} {
		got, err := dicom.ParseRange(tc.header, 100)
		if err != nil || got.Start != tc.start || got.End != tc.end || got.Length() != tc.end-tc.start+1 {
			t.Errorf("ParseRange(%q) = %+v, err=%v; want %d-%d", tc.header, got, err, tc.start, tc.end)
		}
	}
	for _, header := range []string{
		"", "items=0-1", "bytes=", "bytes=0-1,2-3", "bytes=100-100",
		"bytes=9-100", "bytes=5-4", "bytes=-0", "bytes=abc-def",
		"bytes=--1", "bytes=0-9223372036854775808", "bytes=+1-2",
	} {
		if _, err := dicom.ParseRange(header, 100); err == nil {
			t.Errorf("ParseRange(%q) accepted an invalid or unsatisfied range", header)
		}
	}
	if _, err := dicom.ParseRange("bytes=0-1", 0); err == nil {
		t.Fatal("ParseRange accepted a range for a zero-sized object")
	}
}

func TestLegacyPHPRoutesAreRegistered(t *testing.T) {
	app := newApplication(t, config.Config{StaticRoot: t.TempDir(), UploadRoot: t.TempDir()})
	paths := []string{
		"/api/patient_register.php",
		"/patient_register.php",
		"/患者注射与活性动态/api/patient_register.php",
		"/患者留言/api/patient_register.php",
		"/api/patient_login.php",
		"/patient_login.php",
		"/患者注射与活性动态/api/patient_login.php",
		"/患者留言/api/patient_login.php",
		"/api/doctor_login.php",
		"/doctor_login.php",
		"/医生查看留言/api/doctor_login.php",
		"/医生管理系统/api/doctor_login.php",
		"/api/get_patient_info.php?patient_id=42",
		"/get_patient_info.php?patient_id=42",
		"/患者个人信息/api/get_patient_info.php?patient_id=42",
		"/患者留言/api/get_patient_info.php?patient_id=42",
		"/api/update_patient_info.php?patient_id=42",
		"/update_patient_info.php?patient_id=42",
		"/患者个人信息/api/update_patient_info.php?patient_id=42",
		"/患者注射与活性动态/api/update_patient_info.php?patient_id=42",
		"/api/get_doctor_info.php?doctor_id=7",
		"/get_doctor_info.php?doctor_id=7",
		"/医生查看留言/api/get_doctor_info.php?doctor_id=7",
		"/医生管理系统/api/get_doctor_info.php?doctor_id=7",
		"/api/update_doctor_info.php?doctor_id=7",
		"/update_doctor_info.php?doctor_id=7",
		"/医生查看留言/api/update_doctor_info.php?doctor_id=7",
		"/医生管理系统/api/update_doctor_info.php?doctor_id=7",
		"/api/submit_message.php",
		"/患者留言/api/submit_message.php",
		"/api/get_patient_messages.php?patient_id=42",
		"/患者留言/api/get_patient_messages.php?patient_id=42",
		"/api/retract_message.php",
		"/患者留言/api/retract_message.php",
		"/api/get_messages.php",
		"/医生查看留言/api/get_messages.php",
		"/api/reply_message.php",
		"/医生查看留言/api/reply_message.php",
		"/api/add_injection_record.php",
		"/患者注射与活性动态/api/add_injection_record.php",
		"/api/get_injection_records.php",
		"/患者注射与活性动态/api/get_injection_records.php",
		"/api/update_injection_record.php",
		"/患者注射与活性动态/api/update_injection_record.php",
		"/api/delete_injection_record.php",
		"/患者注射与活性动态/api/delete_injection_record.php",
		"/api/export_pdf.php?patient_id=42",
		"/患者注射与活性动态/api/export_pdf.php?patient_id=42",
		"/api/print_report.php?patient_id=42",
		"/患者注射与活性动态/api/print_report.php?patient_id=42",
		"/api/upload_dicom.php",
		"/upload_dicom.php",
		"/患者留言/api/upload_dicom.php",
		"/api/get_patient_dicom.php",
		"/get_patient_dicom.php",
		"/患者留言/api/get_patient_dicom.php",
		"/api/delete_dicom.php",
		"/delete_dicom.php",
		"/患者留言/api/delete_dicom.php",
		"/api/dicom-download.php?id=1",
		"/dicom-download.php?id=1",
		"/api/dicom-preview.php?id=1",
		"/dicom-preview.php?id=1",
		"/api/dicom-optimized.php",
		"/api/dicom_optimized.php",
		"/患者留言/api/dicom-optimized.php",
		"/dicom-optimized.php",
		"/dicom_optimized.php",
		"/api/get_patient_ai_data.php",
		"/血友病专用AI/api/get_patient_ai_data.php",
		"/api/send_ai_message.php",
		"/血友病专用AI/api/send_ai_message.php",
		"/api/send_ai_message_stream.php",
		"/血友病专用AI/api/send_ai_message_stream.php",
		"/管理员/api/admin.php",
		"/管理员/api/patients.php?action=list",
		"/管理员/api/doctors.php?action=list",
		"/管理员/api/messages.php?action=list",
		"/管理员/api/logs.php",
		"/医生管理系统/api/patients.php?action=list",
	}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, req)
		if response.Code == http.StatusNotFound {
			t.Errorf("legacy route %s returned 404; route was not registered", path)
		}
	}
}

func TestCORSUsesExactAllowlist(t *testing.T) {
	app := newApplication(t, config.Config{
		StaticRoot:         t.TempDir(),
		UploadRoot:         t.TempDir(),
		CORSAllowedOrigins: []string{"https://allowed.example"},
	})

	// Exercise an API response as well as healthz.  Feature handlers must not
	// overwrite the server-wide allowlist with a wildcard after middleware has
	// selected the origin.
	allowed := httptest.NewRequest(http.MethodGet, "/api/get_patient_messages.php?patient_id=42", nil)
	allowed.Header.Set("Origin", "https://allowed.example")
	allowedResponse := httptest.NewRecorder()
	app.ServeHTTP(allowedResponse, allowed)
	if got := allowedResponse.Header().Get("Access-Control-Allow-Origin"); got != "https://allowed.example" {
		t.Fatalf("allowed origin header = %q, want exact allowlisted origin", got)
	}

	for _, origin := range []string{"https://evil.example", "https://allowed.example.evil", "https://allowed.example/"} {
		t.Run(origin, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/get_patient_messages.php?patient_id=42", nil)
			req.Header.Set("Origin", origin)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, req)
			if got := response.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Fatalf("disallowed origin %q received Access-Control-Allow-Origin=%q", origin, got)
			}
		})
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	preflight.Header.Set("Origin", "https://evil.example")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
	response := httptest.NewRecorder()
	app.ServeHTTP(response, preflight)
	if response.Code != http.StatusForbidden {
		t.Fatalf("disallowed preflight status = %d, want 403", response.Code)
	}
}
