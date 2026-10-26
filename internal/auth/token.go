// Package auth contains the compatibility handlers for the legacy PHP API.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Principal is the authenticated subject carried by an access token.
// Role is currently either patient or doctor for the legacy API.
type Principal struct {
	UserID int64  `json:"user_id"`
	Role   string `json:"role"`
}

var (
	ErrInvalidToken = errors.New("invalid bearer token")
	ErrExpiredToken = errors.New("bearer token expired")
	ErrTokenConfig  = errors.New("token manager is not configured")
)

// TokenManager issues and authenticates compact HMAC-SHA256 signed tokens.
// The token format is deliberately JWT-compatible (but this package does not
// trust any JWT implementation defaults): a fixed HS256 header, a JSON
// payload, and a base64url encoded MAC over header.payload.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

type tokenHeader struct {
	Type      string `json:"typ"`
	Algorithm string `json:"alg"`
}

type tokenClaims struct {
	UserID       int64  `json:"user_id"`
	Role         string `json:"role"`
	Issued       int64  `json:"iat"`
	Expiry       int64  `json:"exp"`
	ExpiryMillis int64  `json:"exp_ms,omitempty"`
}

// decodeCanonicalSegment decodes a raw base64url token segment and rejects
// alternate encodings that decode to the same bytes. Authentication signs the
// textual token segments, so accepting non-canonical encodings would make the
// token format ambiguous even when the decoded values are unchanged.
func decodeCanonicalSegment(segment string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return nil, ErrInvalidToken
	}
	canonical := base64.RawURLEncoding.EncodeToString(decoded)
	if !hmac.Equal([]byte(canonical), []byte(segment)) {
		return nil, ErrInvalidToken
	}
	return decoded, nil
}

// NewTokenManager creates a signer with the supplied secret and token TTL.
// A configuration error is returned by Issue/Authenticate when secret or TTL
// is unusable; keeping construction infallible makes wiring from config
// straightforward.
func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

// Issue creates a bearer token and returns its exact expiry time in UTC.
func (m *TokenManager) Issue(userID int64, role string) (token string, expiresAt time.Time, err error) {
	if m == nil || len(m.secret) == 0 || m.ttl <= 0 {
		return "", time.Time{}, ErrTokenConfig
	}
	if userID <= 0 || strings.TrimSpace(role) == "" {
		return "", time.Time{}, fmt.Errorf("%w: invalid principal", ErrInvalidToken)
	}

	now := time.Now().UTC()
	expiresAt = now.Add(m.ttl)
	claims := tokenClaims{
		UserID:       userID,
		Role:         role,
		Issued:       now.Unix(),
		Expiry:       expiresAt.Unix(),
		ExpiryMillis: expiresAt.UnixMilli(),
	}
	header, err := json.Marshal(tokenHeader{Type: "JWT", Algorithm: "HS256"})
	if err != nil {
		return "", time.Time{}, err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}
	headerPart := base64.RawURLEncoding.EncodeToString(header)
	payloadPart := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(headerPart + "." + payloadPart))
	signaturePart := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return headerPart + "." + payloadPart + "." + signaturePart, expiresAt, nil
}

// Authenticate validates the Authorization header and returns the token's
// principal. The header is the sole accepted source of identity; legacy
// X-Login-* headers and query parameters are intentionally ignored.
func (m *TokenManager) Authenticate(r *http.Request) (Principal, error) {
	if m == nil || len(m.secret) == 0 || m.ttl <= 0 {
		return Principal{}, ErrTokenConfig
	}
	if r == nil {
		return Principal{}, ErrInvalidToken
	}
	authorizationValues := r.Header.Values("Authorization")
	// Reject ambiguous duplicate Authorization fields instead of selecting one
	// based on the net/http header-map order.
	if len(authorizationValues) != 1 {
		return Principal{}, ErrInvalidToken
	}
	authorization := strings.TrimSpace(authorizationValues[0])
	parts := strings.Fields(authorization)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return Principal{}, ErrInvalidToken
	}

	segments := strings.Split(parts[1], ".")
	if len(segments) != 3 || segments[0] == "" || segments[1] == "" || segments[2] == "" {
		return Principal{}, ErrInvalidToken
	}
	headerBytes, err := decodeCanonicalSegment(segments[0])
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var header tokenHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Type != "JWT" || header.Algorithm != "HS256" {
		return Principal{}, ErrInvalidToken
	}

	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(segments[0] + "." + segments[1]))
	expected := mac.Sum(nil)
	actual, err := decodeCanonicalSegment(segments[2])
	if err != nil || !hmac.Equal(expected, actual) {
		return Principal{}, ErrInvalidToken
	}

	payloadBytes, err := decodeCanonicalSegment(segments[1])
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var claims tokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if claims.UserID <= 0 || strings.TrimSpace(claims.Role) == "" || claims.Issued <= 0 || claims.Expiry <= 0 {
		return Principal{}, ErrInvalidToken
	}
	now := time.Now().UTC()
	if (claims.ExpiryMillis > 0 && claims.ExpiryMillis <= now.UnixMilli()) ||
		(claims.ExpiryMillis <= 0 && claims.Expiry <= now.Unix()) {
		return Principal{}, ErrExpiredToken
	}
	return Principal{UserID: claims.UserID, Role: claims.Role}, nil
}
