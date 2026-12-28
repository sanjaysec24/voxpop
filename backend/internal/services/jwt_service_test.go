package services

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testJWTSecret = "test-secret-that-is-at-least-32-characters-long"

func TestJWTGenerateAndVerify(t *testing.T) {
	manager, err := NewJWTManager(testJWTSecret, 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	tokenStr, err := manager.GenerateToken("507f1f77bcf86cd799439011", "creator@example.com")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := manager.VerifyToken(tokenStr)
	if err != nil {
		t.Fatalf("VerifyToken failed: %v", err)
	}

	if claims.Subject != "507f1f77bcf86cd799439011" {
		t.Errorf("expected subject 507f1f77bcf86cd799439011, got %s", claims.Subject)
	}
	if claims.Email != "creator@example.com" {
		t.Errorf("expected email creator@example.com, got %s", claims.Email)
	}
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatal("expected IssuedAt and ExpiresAt claims to be set")
	}
	ttl := claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time)
	if ttl < 23*time.Hour || ttl > 25*time.Hour {
		t.Errorf("expected ~24h token TTL, got %v", ttl)
	}
}

func TestJWTRejectsExpiredToken(t *testing.T) {
	manager, err := NewJWTManager(testJWTSecret, 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	now := time.Now().UTC()
	expiredClaims := AuthClaims{
		Email: "creator@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "507f1f77bcf86cd799439011",
			IssuedAt:  jwt.NewNumericDate(now.Add(-25 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(now.Add(-1 * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims)
	signed, err := token.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("SignedString failed: %v", err)
	}

	_, err = manager.VerifyToken(signed)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
	}
}

func TestJWTRejectsInvalidSignature(t *testing.T) {
	issuer, err := NewJWTManager("another-secret-that-is-also-at-least-32-chars", 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}
	verifier, err := NewJWTManager(testJWTSecret, 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	tokenStr, err := issuer.GenerateToken("507f1f77bcf86cd799439011", "creator@example.com")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	_, err = verifier.VerifyToken(tokenStr)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for invalid signature, got %v", err)
	}
}

func TestJWTRejectsWrongSigningAlgorithm(t *testing.T) {
	verifier, err := NewJWTManager(testJWTSecret, 24*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}

	now := time.Now().UTC()
	claims := AuthClaims{
		Email: "creator@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "507f1f77bcf86cd799439011",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	signed, err := token.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("SignedString failed: %v", err)
	}

	_, err = verifier.VerifyToken(signed)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for HS512 token, got %v", err)
	}
}
