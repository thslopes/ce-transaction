package accesscrypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	app "ce-transactions/internal/application/access"
)

type tokenClaims struct {
	Subject string    `json:"sub"`
	Expiry  time.Time `json:"exp"`
	Purpose string    `json:"purpose"`
}

type TokenSigner struct {
	secret []byte
	clock  func() time.Time
}

func NewTokenSigner(secret []byte, clock func() time.Time) *TokenSigner {
	if clock == nil {
		clock = time.Now
	}
	return &TokenSigner{secret: secret, clock: clock}
}

func (s *TokenSigner) Sign(claims app.TokenClaims) (string, error) {
	payload, err := json.Marshal(tokenClaims(claims))
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payload)
	signature := s.sign(payloadB64)
	return payloadB64 + "." + signature, nil
}

func (s *TokenSigner) Verify(token string) (app.TokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return app.TokenClaims{}, app.ErrInvalidToken
	}
	payloadB64, signature := parts[0], parts[1]
	if !hmac.Equal([]byte(signature), []byte(s.sign(payloadB64))) {
		return app.TokenClaims{}, app.ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return app.TokenClaims{}, app.ErrInvalidToken
	}
	var claims tokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return app.TokenClaims{}, app.ErrInvalidToken
	}
	if !claims.Expiry.After(s.clock().UTC()) {
		return app.TokenClaims{}, app.ErrExpiredToken
	}
	return app.TokenClaims(claims), nil
}

func (s *TokenSigner) sign(payload string) string {
	h := hmac.New(sha256.New, s.secret)
	_, _ = h.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
