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
  2. GorillaCSRFMiddleware:
     a. Reads _csrf cookie → HMAC verify → base token
     b. For templates: generates XOR-masked token via csrf.Token(r)
     c. For POST/PUT/DELETE: unmasks X-CSRF-Token header → constant-time compare with base token
     d. Validates Origin/Referer headers
```

### PocketBase Adapter

gorilla/csrf expects `func(http.Handler) http.Handler` middleware. PocketBase uses `func(e *core.RequestEvent) error`. The adapter bridges these:

```go
func GorillaCSRFMiddleware(authKey []byte, logger *slog.Logger) func(e *core.RequestEvent) error {
    protect := csrf.Protect(authKey,
        csrf.Secure(true),
        csrf.RequestHeader("X-CSRF-Token"),
        csrf.CookieName("_csrf"),
        csrf.Path("/"),
        csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            reason := csrf.FailureReason(r)
            logger.Warn("CSRF validation failed", "reason", reason, "path", r.URL.Path)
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
        handler.ServeHTTP(e.Response, e.Request)
        return nextErr
    }
}
```

### Auth Key Management

- **Source**: `CSRF_AUTH_KEY` environment variable (base64-encoded 32 bytes)
- **Fallback**: If unset, generate random key at startup + log warning
- **Rationale**: Environment variables are the standard approach for secret management. `godotenv` is already in the dependency tree for local development.

## Changes

### New Files

| File | Purpose |
|---|---|
| `internal/auth/csrf.go` | GorillaCSRFMiddleware adapter + auth key loading |
| `migrations/000002_remove_csrf_from_sessions.go` | Remove csrfToken field from sessions collection |

### Modified Files

| File | Change |
|---|---|
| `main.go` | Load CSRF_AUTH_KEY, replace middleware registration, apply gorilla/csrf globally |
| `internal/auth/session.go` | Remove csrfToken generation from CreateSession, remove GetCSRFToken method |
| `internal/auth/middleware.go` | Remove CSRFMiddleware function, remove csrfToken context embedding from SessionMiddleware |
| `internal/shared/context.go` | Remove WithCSRFToken / CSRFTokenFromContext |
| `internal/todo/handlers.go` | Replace `shared.CSRFTokenFromContext(ctx)` with `csrf.Token(e.Request)` |
| `go.mod` / `go.sum` | Add github.com/gorilla/csrf dependency |

### Deleted Code

- `CSRFMiddleware` in `internal/auth/middleware.go`
- `GetCSRFToken` in `internal/auth/session.go`
- csrfToken generation in `CreateSession`
- `WithCSRFToken` / `CSRFTokenFromContext` in `internal/shared/context.go`
- `csrfToken` field in sessions collection schema

### No Changes Required

- Template files (receive csrfToken as a string parameter from handlers — source changes but interface doesn't)
- HTMX `hx-headers` pattern (still sends `X-CSRF-Token` header)
- Session management (CreateSession, ValidateSession, ExtendSession, DeleteSession, CleanupExpired)
- Cookie security settings for session_id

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

- Update existing CSRF tests to work with gorilla/csrf (provide dummy auth key, set _csrf cookie)
- Verify adapter correctly bridges PocketBase RequestEvent and gorilla/csrf
- Verify csrf.Token(r) returns masked tokens that change per request
- Integration test: full login → CSRF-protected POST flow
- Verify CSRF failure logging works

## Risks and Mitigations

| Risk | Mitigation |
|---|---|
| Adapter doesn't correctly bridge error handling | gorilla/csrf error handler writes directly to ResponseWriter, bypassing PocketBase error chain. Test explicitly. |
| Existing tests break due to CSRF cookie setup | Provide test helper that sets up gorilla/csrf cookie for test requests |
| Auth key rotation invalidates active CSRF cookies | Users just need to re-submit forms. Session auth is unaffected. Acceptable trade-off. |
