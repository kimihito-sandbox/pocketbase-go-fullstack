package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	gorillacsrf "github.com/gorilla/csrf"
	"github.com/pocketbase/pocketbase/core"
)

const csrfAuthKeyLength = 32

// LoadCSRFAuthKey loads the CSRF auth key from CSRF_AUTH_KEY env var.
// If unset, generates a random key (suitable for dev only).
func LoadCSRFAuthKey() ([]byte, error) {
	encoded := os.Getenv("CSRF_AUTH_KEY")
	if encoded == "" {
		key := make([]byte, csrfAuthKeyLength)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("failed to generate CSRF auth key: %w", err)
		}
		return key, nil
	}

	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("CSRF_AUTH_KEY is not valid base64: %w", err)
	}
	if len(key) != csrfAuthKeyLength {
		return nil, fmt.Errorf("CSRF_AUTH_KEY must decode to %d bytes, got %d", csrfAuthKeyLength, len(key))
	}
	return key, nil
}

// GorillaCSRFMiddleware creates a PocketBase middleware that bridges to gorilla/csrf.
func GorillaCSRFMiddleware(authKey []byte, isDev bool, logger *slog.Logger) func(e *core.RequestEvent) error {
	protect := gorillacsrf.Protect(authKey,
		gorillacsrf.Secure(!isDev),
		gorillacsrf.RequestHeader("X-CSRF-Token"),
		gorillacsrf.CookieName("_csrf"),
		gorillacsrf.Path("/"),
		gorillacsrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reason := gorillacsrf.FailureReason(r)
			logger.Warn("CSRF validation failed",
				"reason", reason.Error(),
				"path", r.URL.Path,
				"method", r.Method,
			)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte("Forbidden"))
		})),
	)
	return func(e *core.RequestEvent) error {
		var nextErr error
		handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			e.Request = r // gorilla/csrf embeds token in r's context
			nextErr = e.Next()
		}))
		r := e.Request
		if isDev {
			r = gorillacsrf.PlaintextHTTPRequest(r)
		}
		handler.ServeHTTP(e.Response, r)
		return nextErr
	}
}
