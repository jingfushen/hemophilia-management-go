package dicom

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hemophilia-go/internal/auth"
)

func TestRegisterProtectsAllLegacyAliases(t *testing.T) {
	mux := http.NewServeMux()
	root := t.TempDir()
	Register(mux, nil, nil, root, 1024, 0)
	for _, path := range []string{
		"/api/upload_dicom.php", "/患者留言/api/get_patient_dicom.php", "/dicom-optimized.php",
		"/api/dicom-preview.php", "/dicom-download.php", "/delete_dicom.php",
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized && rr.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s status = %d, want auth or method rejection", path, rr.Code)
		}
		if strings.Contains(rr.Body.String(), root) {
			t.Errorf("response for %s appears to expose an upload path", path)
		}
	}
}

func TestRegisterDoesNotServeUploadRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+string(os.PathSeparator)+"secret.dcm", []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, nil, nil, root, 1024, 0)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/secret.dcm", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("direct upload-root path status = %d, want 404", rr.Code)
	}
}

func TestDeleteBatchRejectsOversizedFormBody(t *testing.T) {
	tokens := auth.NewTokenManager("dicom-form-test-secret", time.Hour)
	token, _, err := tokens.Issue(42, "patient")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, &sql.DB{}, tokens, t.TempDir(), 1<<20, 0)

	body := "patient_id=42&batch_id=" + strings.Repeat("a", 1<<20)
	req := httptest.NewRequest(http.MethodPost, "/api/delete_dicom.php", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized form status = %d, want 413; body=%s", rr.Code, rr.Body.String())
	}
}

func TestDeleteBatchFormWithinLimitStillParses(t *testing.T) {
	tokens := auth.NewTokenManager("dicom-form-test-secret", time.Hour)
	token, _, err := tokens.Issue(42, "patient")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, &sql.DB{}, tokens, t.TempDir(), 1<<20, 0)

	// Keep the body below the explicit cap and use an invalid batch value so
	// the handler returns after parsing, without reaching the zero-value DB.
	body := "patient_id=42&batch_id=" + strings.Repeat("a", (1<<20)-64)
	req := httptest.NewRequest(http.MethodPost, "/api/delete_dicom.php", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("within-limit form status = %d, want 400 after parsing; body=%s", rr.Code, rr.Body.String())
	}
}
