# gorilla/csrf Migration Design

## Summary

Replace the custom CSRF token implementation with gorilla/csrf to gain library-grade security features (XOR token masking, constant-time comparison, Origin/Referer validation, HMAC-signed cookies). Session management remains unchanged.

## Motivation

The current CSRF implementation is functional but lacks several security mechanisms that gorilla/csrf provides out of the box:

- **Token masking (BREACH mitigation)**: Current implementation sends the same token on every request, making it vulnerable to BREACH attacks in HTTPS + HTTP compression environments. gorilla/csrf applies a fresh XOR one-time-pad per request.
- **Constant-time comparison**: Current implementation uses `!=` string comparison, which is theoretically vulnerable to timing attacks. gorilla/csrf uses `crypto/subtle.ConstantTimeCompare`.
- **Origin/Referer validation**: Current implementation has no secondary defense if a token leaks. gorilla/csrf validates Origin and Referer headers on state-changing requests.
- **HMAC-signed cookie**: gorilla/csrf stores the base CSRF token in an HMAC-authenticated cookie, preventing tampering.

## Architecture

### Current Flow

```
Login → DB: sessions { token, userId, csrfToken, expiresAt }
       Cookie: session_id=abc123

Request:
  1. SessionMiddleware: Cookie → DB lookup → csrfToken → context
  2. CSRFMiddleware: context csrfToken vs X-CSRF-Token header
```

### New Flow

```
Login → DB: sessions { token, userId, expiresAt }  (csrfToken removed)
       Cookie: session_id=abc123

First request:
  gorilla/csrf sets Cookie: _csrf=HMAC_signed(base_token)

Subsequent requests:
  1. SessionMiddleware: Cookie → DB lookup → user → context (no CSRF here)
  2. GorillaCSRFMiddleware (scoped to protectedCSRF group):
     a. Reads _csrf cookie → HMAC verify → base token
     b. For templates: generates XOR-masked token via csrf.Token(r)
     c. For POST/PUT/DELETE: unmasks X-CSRF-Token header → constant-time compare with base token
     d. Validates Origin/Referer headers
```

### Middleware Scope and Ordering

gorilla/csrf is **NOT applied globally**. It is scoped to the `protected` route group (all authenticated routes). gorilla/csrf automatically skips validation on safe methods (GET/HEAD/OPTIONS) while still making `csrf.Token(r)` available for template rendering. The `protectedCSRF` subgroup is removed since gorilla/csrf handles method discrimination internally.

```
se.Router.BindFunc(auth.SessionMiddleware(sm))        // 1st: global — session lookup
  ├── authGroup (RedirectIfAuth)                       // login/register — no CSRF
  ├── POST /logout                                     // no CSRF (same as current)
  ├── protected (RequireAuth)                          // 2nd: gorilla/csrf here
  │   ├── GET /todos                                   // csrf.Token(r) available for templates
  │   ├── GET /todos/filter
  │   ├── GET /todos/{id}
  │   ├── GET /todos/{id}/edit
  │   ├── POST /todos                                  // CSRF validated
  │   ├── PATCH /todos/{id}/toggle                     // CSRF validated
  │   ├── PUT /todos/{id}                              // CSRF validated
  │   ├── DELETE /todos/{id}                           // CSRF validated
  │   ├── GET /categories
  │   ├── POST /categories                             // CSRF validated
  │   └── DELETE /categories/{id}                      // CSRF validated
```

This ensures:
- Login/register pages work without CSRF tokens (no authenticated session yet)
- Logout works without CSRF (same as current behavior)
- GET routes can render CSRF tokens in templates via `csrf.Token(r)`
- State-changing requests are automatically validated by gorilla/csrf

### PocketBase Adapter

gorilla/csrf expects `func(http.Handler) http.Handler` middleware. PocketBase uses `func(e *core.RequestEvent) error`. The adapter bridges these:

```go
func GorillaCSRFMiddleware(authKey []byte, isDev bool, logger *slog.Logger) func(e *core.RequestEvent) error {
    protect := csrf.Protect(authKey,
        csrf.Secure(!isDev),
        csrf.RequestHeader("X-CSRF-Token"),
        csrf.CookieName("_csrf"),
        csrf.Path("/"),
        csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            reason := csrf.FailureReason(r)
            logger.Warn("CSRF validation failed", "reason", reason, "path", r.URL.Path)
            w.Header().Set("Content-Type", "text/plain")
            w.WriteHeader(http.StatusForbidden)
            w.Write([]byte("Forbidden"))
        })),
    )
    return func(e *core.RequestEvent) error {
        var nextErr error
        var errHandlerCalled bool
        handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            e.Request = r // gorilla/csrf embeds token in r's context
            nextErr = e.Next()
        }))
        handler.ServeHTTP(e.Response, e.Request)
        if errHandlerCalled {
            return nil // response already written by error handler
        }
        return nextErr
    }
}
```

**Error handling**: When gorilla/csrf rejects a request, its error handler writes directly to the ResponseWriter, bypassing PocketBase's error chain. This is acceptable because:
- The response is a simple 403 with "Forbidden" body — same as current behavior
- HTMX clients already handle non-2xx responses via `htmx:responseError` event
- The failure reason is logged server-side for monitoring

### Auth Key Management

- **Source**: `CSRF_AUTH_KEY` environment variable (base64-encoded 32 bytes)
- **Validation**: Must decode to exactly 32 bytes. App exits with error if env var is present but invalid.
- **Fallback**: If unset, generate random key at startup + log warning. This means CSRF cookies are invalidated on restart during development — acceptable for dev, not for production.
- **Rationale**: Environment variables are the standard approach for secret management. `godotenv` is already in the dependency tree for local development.

## Changes

### New Files

| File | Purpose |
|---|---|
| `internal/auth/csrf.go` | GorillaCSRFMiddleware adapter + LoadCSRFAuthKey helper |
| `migrations/000004_remove_csrf_from_sessions.go` | Remove csrfToken field from sessions collection |

### Modified Files

| File | Change |
|---|---|
| `main.go` | Load CSRF_AUTH_KEY, add `protected.BindFunc(auth.GorillaCSRFMiddleware(key, isDev, logger))`, remove `protectedCSRF` group entirely (move routes to `protected`), pass `isDev` |
| `internal/auth/session.go` | Remove csrfToken generation from CreateSession, remove GetCSRFToken method |
| `internal/auth/middleware.go` | Remove CSRFMiddleware function, remove csrfToken context embedding from SessionMiddleware |
| `internal/shared/context.go` | Remove WithCSRFToken / CSRFTokenFromContext |
| `internal/todo/handlers.go` | Replace `shared.CSRFTokenFromContext(ctx)` with `csrf.Token(e.Request)` |
| `go.mod` / `go.sum` | Add github.com/gorilla/csrf dependency |

### Test Files Requiring Updates

| File | Change |
|---|---|
| `internal/auth/middleware_test.go` | Remove `TestCSRFMiddleware_BlocksWithoutToken`, remove `WithCSRFToken`/`CSRFTokenFromContext` from `TestContextHelpers` |
| `internal/auth/session_test.go` | Remove tests for GetCSRFToken, update CreateSession tests (no csrfToken) |
| `internal/todo/handlers_test.go` | Replace `sm.GetCSRFToken()` setup with gorilla/csrf test helper |
| `internal/category/handlers_test.go` | Replace `sm.GetCSRFToken()` setup with gorilla/csrf test helper |
| `integration_test.go` | Replace CSRF token extraction with gorilla/csrf cookie + masked token flow |

### CSRF Test Helper

Provide a shared test helper to set up gorilla/csrf in tests:

```go
// internal/auth/csrf_test_helper.go (build tag: testing)
func SetupCSRFForTest(r *http.Request, w http.ResponseWriter) string {
    // Use a fixed test auth key
    // Generate a valid _csrf cookie and masked token
    // Return the masked token for use in X-CSRF-Token header
}
```

### Deleted Code

- `CSRFMiddleware` in `internal/auth/middleware.go`
- `GetCSRFToken` in `internal/auth/session.go`
- csrfToken generation in `CreateSession`
- `WithCSRFToken` / `CSRFTokenFromContext` in `internal/shared/context.go`
- `csrfToken` field in sessions collection schema

### No Changes Required

- **Template files** — receive csrfToken as a string parameter from handlers; source changes but interface doesn't
- **HTMX `hx-headers` pattern** — still sends `X-CSRF-Token` header
- **Session management** — CreateSession, ValidateSession, ExtendSession, DeleteSession, CleanupExpired
- **Cookie security settings** for session_id
- **`internal/auth/handlers.go`** — CreateSession callers work unchanged (csrfToken generation simply removed from inside CreateSession)
- **`internal/category/handlers.go`** — does not pass CSRF tokens to templates (category endpoints return partial HTML without forms); gorilla/csrf validation happens at middleware level

## Dependencies

| Package | Purpose |
|---|---|
| `github.com/gorilla/csrf` | CSRF protection middleware |
| `github.com/gorilla/securecookie` | Auto-included as gorilla/csrf dependency |

## Security Properties After Migration

| Mechanism | Provider |
|---|---|
| Token generation (crypto/rand, 32 bytes) | gorilla/csrf |
| XOR masking (BREACH mitigation) | gorilla/csrf |
| Constant-time comparison | gorilla/csrf |
| Origin/Referer validation | gorilla/csrf |
| HMAC-signed cookie | gorilla/csrf |
| Vary: Cookie header | gorilla/csrf |
| Error type logging | Custom error handler |
| Session management | Unchanged (custom SessionManager) |
| Session cookie (HttpOnly, Secure, SameSite=Lax) | Unchanged |

## Testing Strategy

- Provide a CSRF test helper that generates valid gorilla/csrf cookies and masked tokens for test requests
- Update existing CSRF tests to use the test helper instead of `sm.GetCSRFToken()`
- Remove tests for deleted code (CSRFMiddleware, GetCSRFToken, CSRF context helpers)
- Add new tests for the GorillaCSRFMiddleware adapter:
  - Verify adapter correctly bridges PocketBase RequestEvent and gorilla/csrf
  - Verify CSRF failure returns 403 and logs the failure reason
  - Verify csrf.Token(r) returns masked tokens that change per request
- Integration test: full login → GET (obtain _csrf cookie + masked token) → CSRF-protected POST flow
- Verify `csrf.Secure(false)` is used in test/dev environments

## Risks and Mitigations

| Risk | Mitigation |
|---|---|
| Error handler bypasses PocketBase response pipeline | Acceptable: response is a simple 403 matching current behavior. HTMX handles non-2xx via htmx:responseError. Failure reason is logged server-side. |
| Existing tests break due to CSRF cookie setup | Provide shared test helper that generates valid gorilla/csrf state for test requests |
| Auth key rotation invalidates active CSRF cookies | Users just need to re-submit forms. Session auth is unaffected. Acceptable trade-off. |
| `csrf.Secure(true)` breaks local HTTP development | Pass `isDev` flag to adapter; set `csrf.Secure(!isDev)` |
| Invalid CSRF_AUTH_KEY env var (wrong length, bad base64) | Validate at startup; exit with clear error message if invalid |
| CSRF cookies invalidated on dev server restart (random fallback key) | Expected dev behavior; document in README or .env.example |
