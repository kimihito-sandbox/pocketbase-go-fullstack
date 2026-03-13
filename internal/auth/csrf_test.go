package auth_test

import (
	"encoding/base64"
	"log/slog"
	"os"
	"testing"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
)

func TestLoadCSRFAuthKey_FromEnv(t *testing.T) {
	// Generate a valid 32-byte key, base64 encode it
	validKey := make([]byte, 32)
	for i := range validKey {
		validKey[i] = byte(i)
	}
	encoded := base64.StdEncoding.EncodeToString(validKey)

	t.Setenv("CSRF_AUTH_KEY", encoded)
	key, err := auth.LoadCSRFAuthKey()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(key))
	}
}

func TestLoadCSRFAuthKey_InvalidBase64(t *testing.T) {
	t.Setenv("CSRF_AUTH_KEY", "not-valid-base64!!!")
	_, err := auth.LoadCSRFAuthKey()
	if err == nil {
		t.Fatal("expected error for invalid base64")
	}
}

func TestLoadCSRFAuthKey_WrongLength(t *testing.T) {
	// 16 bytes instead of 32
	shortKey := make([]byte, 16)
	encoded := base64.StdEncoding.EncodeToString(shortKey)

	t.Setenv("CSRF_AUTH_KEY", encoded)
	_, err := auth.LoadCSRFAuthKey()
	if err == nil {
		t.Fatal("expected error for wrong key length")
	}
}

func TestLoadCSRFAuthKey_Unset_GeneratesRandom(t *testing.T) {
	os.Unsetenv("CSRF_AUTH_KEY")
	key, err := auth.LoadCSRFAuthKey()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(key))
	}
}

func TestGorillaCSRFMiddleware_AllowsGET(t *testing.T) {
	authKey := make([]byte, 32)
	logger := slog.Default()

	middleware := auth.GorillaCSRFMiddleware(authKey, true, logger)
	_ = middleware // will test via HTTP once integrated
	// For now, verify it returns a function
	if middleware == nil {
		t.Fatal("expected non-nil middleware")
	}
}
