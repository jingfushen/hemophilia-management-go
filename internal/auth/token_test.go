package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTokenManagerIssueAndAuthenticate(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Minute)
	token, expiresAt, err := manager.Issue(42, "patient")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if token == "" || expiresAt.Before(time.Now()) {
		t.Fatalf("Issue() returned token/expiry = %q/%v", token, expiresAt)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/get_patient_info.php?patient_id=42", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	principal, err := manager.Authenticate(req)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if principal != (Principal{UserID: 42, Role: "patient"}) {
		t.Fatalf("principal = %+v", principal)
	}
}

func TestTokenManagerRejectsTamperingAndNonBearerIdentity(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Minute)
	token, _, err := manager.Issue(7, "doctor")
	if err != nil {
		t.Fatal(err)
	}
	segments := strings.Split(token, ".")
	if len(segments) != 3 {
		t.Fatalf("issued token has %d segments", len(segments))
	}

	// The final signature character contains two pad bits for a 32-byte MAC.
	// Changing one of those bits creates a different textual representation but
	// decodes to the same signature bytes.
	const base64URLAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	signatureBytes, err := base64.RawURLEncoding.DecodeString(segments[2])
	if err != nil {
		t.Fatalf("decode issued signature: %v", err)
	}
	lastIndex := strings.IndexByte(base64URLAlphabet, segments[2][len(segments[2])-1])
	if lastIndex < 0 || lastIndex&3 != 0 {
		t.Fatalf("issued signature does not have canonical two-bit padding: %q", segments[2])
	}
	nonCanonicalSignature := segments[2][:len(segments[2])-1] + string(base64URLAlphabet[lastIndex+1])
	decodedNonCanonical, err := base64.RawURLEncoding.DecodeString(nonCanonicalSignature)
	if err != nil {
		t.Fatalf("decode non-canonical signature: %v", err)
	}
	if !bytes.Equal(signatureBytes, decodedNonCanonical) {
		t.Fatal("non-canonical signature changed the decoded bytes")
	}
	t.Run("non-canonical equivalent signature encoding", func(t *testing.T) {
		mutated := append([]string(nil), segments...)
		mutated[2] = nonCanonicalSignature
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+strings.Join(mutated, "."))
		if _, err := manager.Authenticate(req); err == nil {
			t.Fatal("Authenticate() accepted a non-canonical equivalent signature")
		}
	})

	// Flip an actual signature byte and re-encode it canonically. This must be
	// rejected by the HMAC comparison independently of canonicalization.
	tamperedSignatureBytes := append([]byte(nil), signatureBytes...)
	tamperedSignatureBytes[0] ^= 1
	tamperedSignature := base64.RawURLEncoding.EncodeToString(tamperedSignatureBytes)
	if tamperedSignature == segments[2] {
		t.Fatal("signature byte tampering did not change its encoding")
	}
	t.Run("real signature byte tampering", func(t *testing.T) {
		mutated := append([]string(nil), segments...)
		mutated[2] = tamperedSignature
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+strings.Join(mutated, "."))
		if _, err := manager.Authenticate(req); err == nil {
			t.Fatal("Authenticate() accepted a byte-tampered signature")
		}
	})

	for name, authorization := range map[string]string{
		"basic": "Basic " + token,
		"empty": "",
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", authorization)
			req.Header.Set("X-User-Id", "7")
			if _, err := manager.Authenticate(req); err == nil {
				t.Fatal("Authenticate() accepted an untrusted credential")
			}
		})
	}
	// A query-string token is never a substitute for Authorization.
	req := httptest.NewRequest(http.MethodGet, "/?token="+token, nil)
	if _, err := manager.Authenticate(req); err == nil {
		t.Fatal("Authenticate() trusted query token")
	}
}

func TestTokenManagerExpires(t *testing.T) {
	manager := NewTokenManager("test-secret", 1100*time.Millisecond)
	token, _, err := manager.Issue(1, "patient")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if _, err := manager.Authenticate(req); err != nil {
			if !errors.Is(err, ErrExpiredToken) {
				t.Fatalf("expiry error = %v", err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("token did not expire")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTokenManagerConfigurationErrors(t *testing.T) {
	for _, manager := range []*TokenManager{
		NewTokenManager("", time.Minute),
		NewTokenManager("secret", 0),
		nil,
	} {
		if _, _, err := manager.Issue(1, "patient"); err == nil {
			t.Fatal("Issue() accepted invalid configuration")
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if _, err := manager.Authenticate(req); err == nil {
			t.Fatal("Authenticate() accepted invalid configuration")
		}
	}
}
