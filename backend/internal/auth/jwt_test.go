package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-at-least-32-bytes-long!!"

func TestGenerateAndParse(t *testing.T) {
	tokenManager := NewTokenManager(testSecret, time.Minute)
	userName := "user-123"

	token, tokenErr := tokenManager.GenerateAccessToken(userName)
	if tokenErr != nil {
		t.Fatalf("generate token error %v", tokenErr)
	}

	claims, claimsErr := tokenManager.ParseAccessToken(token)
	if claimsErr != nil {
		t.Fatalf("parse claims error %v", claimsErr)
	}
	if claims != userName {
		t.Fatalf("got %v, want %v", claims, userName)
	}
}

func TestParseExpired(t *testing.T) {
	tokenManager := NewTokenManager(testSecret, -time.Minute)

	token, tokenErr := tokenManager.GenerateAccessToken("user-123")
	if tokenErr != nil {
		t.Fatalf("generate token error %v", tokenErr)
	}

	_, err := tokenManager.ParseAccessToken(token)
	if !errors.Is(err, jwt.ErrTokenExpired) {
		t.Fatalf("got %v, want %v", err, jwt.ErrTokenExpired)
	}
}

func TestParseWrongSecret(t *testing.T) {
	issuer := NewTokenManager(testSecret, time.Minute)
	verifier := NewTokenManager("another-secret-at-least-32-bytes-long", time.Minute)

	token, tokenErr := issuer.GenerateAccessToken("user-123")
	if tokenErr != nil {
		t.Fatalf("generate token error %v", tokenErr)
	}

	_, err := verifier.ParseAccessToken(token)
	if !errors.Is(err, jwt.ErrTokenSignatureInvalid) {
		t.Fatalf("got %v, want %v", err, jwt.ErrTokenSignatureInvalid)
	}
}

func TestParseGarbage(t *testing.T) {
	tokenManager := NewTokenManager(testSecret, time.Minute)

	_, err := tokenManager.ParseAccessToken("not-a-token")
	if !errors.Is(err, jwt.ErrTokenMalformed) {
		t.Fatalf("got %v, want %v", err, jwt.ErrTokenMalformed)
	}
}
