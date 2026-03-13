package testutil

import (
	"net/http"
	"net/http/httptest"

	gorillacsrf "github.com/gorilla/csrf"
)

// TestCSRFAuthKey is a fixed 32-byte key used in tests.
var TestCSRFAuthKey = []byte("test-csrf-auth-key-32-bytes!!!!!")

// SetupCSRF generates a valid CSRF cookie and masked token for test requests.
// It runs a dummy GET request through gorilla/csrf to obtain the cookie and token,
// then returns them for use in subsequent test requests.
func SetupCSRF(t interface{ Helper(); Fatalf(string, ...any) }) (csrfCookie string, maskedToken string) {
	t.Helper()

	protect := gorillacsrf.Protect(TestCSRFAuthKey,
		gorillacsrf.Secure(false),
		gorillacsrf.RequestHeader("X-CSRF-Token"),
		gorillacsrf.CookieName("_csrf"),
		gorillacsrf.Path("/"),
	)

	var token string
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = gorillacsrf.Token(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	// Extract _csrf cookie
	var cookieValue string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "_csrf" {
			cookieValue = c.Name + "=" + c.Value
			break
		}
	}

	if cookieValue == "" {
		t.Fatalf("gorilla/csrf did not set _csrf cookie")
	}
	if token == "" {
		t.Fatalf("gorilla/csrf did not generate token")
	}

	return cookieValue, token
}
