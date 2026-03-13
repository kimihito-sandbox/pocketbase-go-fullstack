package auth

import (
	"net/http"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"
	"github.com/pocketbase/pocketbase/core"
)

const CookieName = "session_id"

// SessionMiddleware validates the session cookie and adds user to the request context.
// It should be applied as a global middleware via router.BindFunc().
func SessionMiddleware(sm *SessionManager) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		cookie, err := e.Request.Cookie(CookieName)
		if err != nil || cookie.Value == "" {
			return e.Next()
		}

		user, err := sm.ValidateSession(cookie.Value)
		if err != nil {
			ClearSessionCookie(e.Response)
			return e.Next()
		}

		if shouldExtend, _ := sm.ShouldExtend(cookie.Value); shouldExtend {
			_ = sm.ExtendSession(cookie.Value)
			SetSessionCookie(e.Response, cookie.Value)
		}

		csrfToken, _ := sm.GetCSRFToken(cookie.Value)
		ctx := shared.WithUser(e.Request.Context(), user)
		ctx = shared.WithSessionToken(ctx, cookie.Value)
		ctx = shared.WithCSRFToken(ctx, csrfToken)
		e.Request = e.Request.WithContext(ctx)

		return e.Next()
	}
}

// RequireAuth redirects unauthenticated users to /login.
func RequireAuth(e *core.RequestEvent) error {
	if shared.UserFromContext(e.Request.Context()) == nil {
		return e.Redirect(http.StatusFound, "/login")
	}
	return e.Next()
}

// RedirectIfAuth redirects authenticated users to /todos.
func RedirectIfAuth(e *core.RequestEvent) error {
	if shared.UserFromContext(e.Request.Context()) != nil {
		return e.Redirect(http.StatusFound, "/todos")
	}
	return e.Next()
}

// CSRFMiddleware validates the X-CSRF-Token header on state-changing requests.
func CSRFMiddleware(e *core.RequestEvent) error {
	method := e.Request.Method
	if method == "GET" || method == "HEAD" || method == "OPTIONS" {
		return e.Next()
	}
	expected := shared.CSRFTokenFromContext(e.Request.Context())
	actual := e.Request.Header.Get("X-CSRF-Token")
	if expected == "" || actual != expected {
		return e.ForbiddenError("Forbidden", nil)
	}
	return e.Next()
}

func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(SessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}
