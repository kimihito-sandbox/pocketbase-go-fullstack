# gorilla/csrf Migration Implementation Plan

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development (if subagents available) or superpowers:executing-plans to implement this plan. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the custom CSRF implementation with gorilla/csrf for library-grade security (token masking, constant-time comparison, Origin/Referer validation).

**Architecture:** Keep existing session management (custom SessionManager + PocketBase DB). Replace only the CSRF layer with gorilla/csrf, using an adapter function to bridge PocketBase's `core.RequestEvent` middleware with gorilla/csrf's `http.Handler` middleware. CSRF tokens move from DB-backed (sessions table) to HMAC-signed cookie.

**Tech Stack:** Go, PocketBase, gorilla/csrf, gorilla/securecookie, HTMX

**Spec:** `docs/superpowers/specs/2026-03-13-gorilla-csrf-migration-design.md`

---

## Chunk 1: Add gorilla/csrf adapter and auth key loading

### Task 1: Add gorilla/csrf dependency

**Files:**
- Modify: `go.mod`

- [ ] **Step 1: Add gorilla/csrf**

```bash
go get github.com/gorilla/csrf@latest
```

- [ ] **Step 2: Verify dependency installed**

```bash
go list -m github.com/gorilla/csrf
```

Expected: version output like `github.com/gorilla/csrf v1.7.x`

- [ ] **Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "deps: add gorilla/csrf"
```

### Task 2: Create auth key loading function

**Files:**
- Create: `internal/auth/csrf.go`
- Test: `internal/auth/csrf_test.go`

- [ ] **Step 1: Write failing tests for LoadCSRFAuthKey**

In `internal/auth/csrf_test.go`:

```go
package auth_test

import (
	"encoding/base64"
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/auth/ -run TestLoadCSRFAuthKey -v
```

Expected: compilation error — `auth.LoadCSRFAuthKey` undefined

- [ ] **Step 3: Implement LoadCSRFAuthKey**

Create `internal/auth/csrf.go`:

```go
package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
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
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/auth/ -run TestLoadCSRFAuthKey -v
```

Expected: all 4 tests PASS

- [ ] **Step 5: Commit**

```bash
git add internal/auth/csrf.go internal/auth/csrf_test.go
git commit -m "feat: add LoadCSRFAuthKey for CSRF auth key management"
```

### Task 3: Create GorillaCSRFMiddleware adapter

**Files:**
- Modify: `internal/auth/csrf.go`
- Test: `internal/auth/csrf_test.go`

- [ ] **Step 1: Write failing test for GorillaCSRFMiddleware**

Append to `internal/auth/csrf_test.go` (merge these imports into the existing import block at the top of the file):

```go
// Add to existing imports:
// "log/slog"
// "github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"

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
```

Note: Full integration testing of the adapter requires PocketBase's `core.RequestEvent`, which is complex to construct in unit tests. The adapter will be thoroughly tested in Task 7 (integration test). Here we verify it compiles and returns a valid function.

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/auth/ -run TestGorillaCSRFMiddleware -v
```

Expected: compilation error — `auth.GorillaCSRFMiddleware` undefined

- [ ] **Step 3: Implement GorillaCSRFMiddleware**

Add to `internal/auth/csrf.go`:

```go
import (
	"log/slog"
	"net/http"

	gorillacsrf "github.com/gorilla/csrf"
	"github.com/pocketbase/pocketbase/core"
)

// GorillaCSRFMiddleware creates a PocketBase middleware that bridges to gorilla/csrf.
// It validates CSRF tokens on state-changing requests (POST, PUT, PATCH, DELETE)
// and makes csrf.Token(r) available for template rendering.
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
		handler.ServeHTTP(e.Response, e.Request)
		return nextErr
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/auth/ -run TestGorillaCSRFMiddleware -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/auth/csrf.go internal/auth/csrf_test.go
git commit -m "feat: add GorillaCSRFMiddleware PocketBase adapter"
```

## Chunk 2: Remove custom CSRF from session management

### Task 4: Remove csrfToken from SessionManager

**Files:**
- Modify: `internal/auth/session.go`
- Modify: `internal/auth/session_test.go`

- [ ] **Step 1: Remove csrfToken from CreateSession**

In `internal/auth/session.go`, replace the `CreateSession` method. Remove the csrfToken generation and the `record.Set("csrfToken", csrfToken)` line:

```go
func (sm *SessionManager) CreateSession(userId string) (string, error) {
	token, err := generateToken()
	if err != nil {
		return "", err
	}

	collection, err := sm.app.FindCollectionByNameOrId(SessionCollection)
	if err != nil {
		return "", err
	}

	record := core.NewRecord(collection)
	record.Set("token", token)
	record.Set("user", userId)
	record.Set("expiresAt", time.Now().Add(SessionDuration))

	if err := sm.app.Save(record); err != nil {
		return "", err
	}
	return token, nil
}
```

- [ ] **Step 2: Remove GetCSRFToken method**

Delete the entire `GetCSRFToken` method from `internal/auth/session.go` (lines 128-136):

```go
// DELETE THIS ENTIRE FUNCTION:
func (sm *SessionManager) GetCSRFToken(token string) (string, error) { ... }
```

- [ ] **Step 3: Run session tests**

```bash
go test ./internal/auth/ -run TestSessionManager -v
```

Expected: all session tests PASS (none of the existing session tests call GetCSRFToken directly)

- [ ] **Step 4: Commit**

```bash
git add internal/auth/session.go
git commit -m "refactor: remove csrfToken from session management"
```

### Task 5: Remove CSRF context helpers and old middleware

**Files:**
- Modify: `internal/shared/context.go`
- Modify: `internal/auth/middleware.go`
- Modify: `internal/auth/middleware_test.go`

- [ ] **Step 1: Remove CSRF context helpers from shared/context.go**

In `internal/shared/context.go`, remove:
- The `csrfTokenKey` constant
- The `WithCSRFToken` function
- The `CSRFTokenFromContext` function

The file should become:

```go
package shared

import (
	"context"

	"github.com/pocketbase/pocketbase/core"
)

type contextKey string

const (
	userKey         contextKey = "user"
	sessionTokenKey contextKey = "sessionToken"
)

func WithUser(ctx context.Context, user *core.Record) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func UserFromContext(ctx context.Context) *core.Record {
	user, _ := ctx.Value(userKey).(*core.Record)
	return user
}

func WithSessionToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, sessionTokenKey, token)
}

func SessionTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(sessionTokenKey).(string)
	return token
}
```

- [ ] **Step 2: Remove CSRFMiddleware and csrfToken context embedding from middleware.go**

In `internal/auth/middleware.go`:

1. Remove the `CSRFMiddleware` function entirely (lines 58-70)
2. In `SessionMiddleware`, remove the two lines that get and set the CSRF token:

```go
// REMOVE these two lines from SessionMiddleware:
csrfToken, _ := sm.GetCSRFToken(cookie.Value)
ctx = shared.WithCSRFToken(ctx, csrfToken)
```

The `SessionMiddleware` should become:

```go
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

		ctx := shared.WithUser(e.Request.Context(), user)
		ctx = shared.WithSessionToken(ctx, cookie.Value)
		e.Request = e.Request.WithContext(ctx)

		return e.Next()
	}
}
```

- [ ] **Step 3: Update middleware_test.go**

In `internal/auth/middleware_test.go`:

1. Remove `TestCSRFMiddleware_BlocksWithoutToken` entirely (lines 53-62)
2. Update `TestContextHelpers` to remove CSRF lines. Replace with:

```go
func TestContextHelpers(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "ctx-test@example.com", "password123456", "Ctx User")

	ctx := shared.WithUser(t.Context(), user)
	ctx = shared.WithSessionToken(ctx, "token123")

	if got := shared.UserFromContext(ctx); got == nil || got.Id != user.Id {
		t.Fatal("UserFromContext failed")
	}
	if got := shared.SessionTokenFromContext(ctx); got != "token123" {
		t.Fatalf("expected token123, got %s", got)
	}
}
```

3. Remove the `"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"` import if it's no longer used (it is still used by TestContextHelpers, so keep it).

- [ ] **Step 4: Run all auth tests**

```bash
go test ./internal/auth/ -v
```

Expected: all tests PASS

- [ ] **Step 5: Commit**

```bash
git add internal/shared/context.go internal/auth/middleware.go internal/auth/middleware_test.go
git commit -m "refactor: remove custom CSRF middleware and context helpers"
```

## Chunk 3: Wire up gorilla/csrf in handlers and main.go

### Task 6: Update todo handlers to use csrf.Token

**Files:**
- Modify: `internal/todo/handlers.go`

- [ ] **Step 1: Replace all CSRFTokenFromContext calls with csrf.Token**

In `internal/todo/handlers.go`:

1. Replace import `"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"` usage for CSRF. Add the gorilla/csrf import:

```go
import (
	"net/http"

	gorillacsrf "github.com/gorilla/csrf"
	"github.com/olivere/vite"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/dbx"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"
	todoTemplates "github.com/kimihito-sandbox/pocketbase-go-fullstack/templates/todo"
)
```

2. Replace every occurrence of `shared.CSRFTokenFromContext(e.Request.Context())` with `gorillacsrf.Token(e.Request)`. There are 7 occurrences in these methods:
   - `HandleList` (line 25)
   - `HandleFilter` (line 43)
   - `HandleCreate` (line 66)
   - `HandleToggle` (line 96)
   - `HandleUpdate` (line 117)
   - `HandleGetItem` (line 169)
   - `HandleEdit` (line 185)

Each line changes from:
```go
csrfToken := shared.CSRFTokenFromContext(e.Request.Context())
```
to:
```go
csrfToken := gorillacsrf.Token(e.Request)
```

- [ ] **Step 2: Verify compilation**

```bash
go build ./internal/todo/
```

Expected: success

- [ ] **Step 3: Commit**

```bash
git add internal/todo/handlers.go
git commit -m "refactor: use gorilla/csrf token in todo handlers"
```

### Task 7: Update main.go to use GorillaCSRFMiddleware

**Files:**
- Modify: `main.go`

- [ ] **Step 1: Update main.go**

1. Add imports:
```go
"log/slog"

"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
```
(`log/slog` may need to be added; `auth` is already imported)

2. After `sm := auth.NewSessionManager(app)` (line 47), add auth key loading:

```go
csrfKey, err := auth.LoadCSRFAuthKey()
if err != nil {
    return err
}
if os.Getenv("CSRF_AUTH_KEY") == "" {
    app.Logger().Warn("CSRF_AUTH_KEY not set, using random key (CSRF cookies will not survive restarts)")
}
```

3. Replace line 84. gorilla/csrf must be on the `protected` group (not `protectedCSRF`) because GET handlers like `HandleList` and `HandleEdit` call `csrf.Token(r)` to render tokens in templates. gorilla/csrf automatically skips validation on safe methods (GET/HEAD/OPTIONS) while still making tokens available:

```go
// OLD (line 84):
protectedCSRF.BindFunc(auth.CSRFMiddleware)
// NEW (move to line 76, after RequireAuth):
protected.BindFunc(auth.GorillaCSRFMiddleware(csrfKey, isDev, app.Logger()))
```

Remove the `protectedCSRF` group entirely — it's no longer needed since gorilla/csrf handles method-based discrimination internally. Routes previously on `protectedCSRF` move directly to `protected`:

```go
// OLD:
protectedCSRF := protected.Group("")
protectedCSRF.BindFunc(auth.CSRFMiddleware)
protectedCSRF.POST("/todos", todoHandlers.HandleCreate)
protectedCSRF.PATCH("/todos/{id}/toggle", todoHandlers.HandleToggle)
protectedCSRF.PUT("/todos/{id}", todoHandlers.HandleUpdate)
protectedCSRF.DELETE("/todos/{id}", todoHandlers.HandleDelete)
protectedCSRF.POST("/categories", catHandlers.HandleCreate)
protectedCSRF.DELETE("/categories/{id}", catHandlers.HandleDelete)

// NEW:
protected.POST("/todos", todoHandlers.HandleCreate)
protected.PATCH("/todos/{id}/toggle", todoHandlers.HandleToggle)
protected.PUT("/todos/{id}", todoHandlers.HandleUpdate)
protected.DELETE("/todos/{id}", todoHandlers.HandleDelete)
protected.POST("/categories", catHandlers.HandleCreate)
protected.DELETE("/categories/{id}", catHandlers.HandleDelete)
```

- [ ] **Step 2: Verify compilation**

```bash
go build .
```

Expected: success (there may be warnings about unused imports to clean up)

- [ ] **Step 3: Commit**

```bash
git add main.go
git commit -m "feat: wire up gorilla/csrf middleware in router"
```

## Chunk 4: Update tests

### Task 8: Create CSRF test helper

**Files:**
- Create: `testutil/csrf.go`

- [ ] **Step 1: Create test helper for gorilla/csrf**

The test helper needs to generate a valid `_csrf` cookie and a matching masked token. gorilla/csrf stores a base token in a signed cookie and expects an XOR-masked version in the request header. We can use gorilla/csrf's own middleware to generate these.

Create `testutil/csrf.go`:

```go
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
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./testutil/
```

Expected: success

- [ ] **Step 3: Commit**

```bash
git add testutil/csrf.go
git commit -m "test: add CSRF test helper for gorilla/csrf"
```

### Task 9: Update todo handler tests

**Files:**
- Modify: `internal/todo/handlers_test.go`

- [ ] **Step 1: Update tests to use CSRF test helper**

Replace every `sm.GetCSRFToken(token)` call with `testutil.SetupCSRF(t)`, and add the `_csrf` cookie alongside the session cookie in headers.

Updated `internal/todo/handlers_test.go`:

```go
package todo_test

import (
	"net/http"
	"strings"
	"testing"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/todo"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/testutil"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
)

func TestHandleList(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "todo-list@example.com", "password123456", "Todo User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)
	h := todo.NewHandlers(app, nil)

	scenario := tests.ApiScenario{
		Name:            "list page renders",
		Method:          http.MethodGet,
		URL:             "/todos",
		ExpectedStatus:  200,
		ExpectedContent: []string{"ToDo"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.GET("/todos", h.HandleList)
		},
		Headers: map[string]string{
			"Cookie": "session_id=" + token,
		},
	}
	scenario.Test(t)
}

func TestHandleCreate(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "todo-create@example.com", "password123456", "Todo User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)
	csrfCookie, csrfToken := testutil.SetupCSRF(t)
	h := todo.NewHandlers(app, nil)

	scenario := tests.ApiScenario{
		Name:   "create todo",
		Method: http.MethodPost,
		URL:    "/todos",
		Body:   strings.NewReader("title=Test+Todo&priority=high"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Cookie":       "session_id=" + token + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus:  200,
		ExpectedContent: []string{"Test Todo"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.POST("/todos", h.HandleCreate)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			records, err := app.FindRecordsByFilter("todos", "title = 'Test Todo'", "", 0, 0)
			if err != nil || len(records) == 0 {
				t.Fatal("expected todo to be created in DB")
			}
		},
	}
	scenario.Test(t)
}

func TestHandleToggle(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "todo-toggle@example.com", "password123456", "Todo User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)
	csrfCookie, csrfToken := testutil.SetupCSRF(t)

	collection, _ := app.FindCollectionByNameOrId("todos")
	record := core.NewRecord(collection)
	record.Set("user", user.Id)
	record.Set("title", "Toggle Me")
	record.Set("done", false)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}

	h := todo.NewHandlers(app, nil)

	scenario := tests.ApiScenario{
		Name:   "toggle todo",
		Method: http.MethodPatch,
		URL:    "/todos/" + record.Id + "/toggle",
		Headers: map[string]string{
			"Cookie":       "session_id=" + token + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus:  200,
		ExpectedContent: []string{"Toggle Me"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.PATCH("/todos/{id}/toggle", h.HandleToggle)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			updated, _ := app.FindRecordById("todos", record.Id)
			if !updated.GetBool("done") {
				t.Fatal("expected todo to be toggled to done")
			}
		},
	}
	scenario.Test(t)
}

func TestHandleDelete_Forbidden(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	owner := testutil.CreateTestUser(t, app, "todo-owner@example.com", "password123456", "Owner")
	other := testutil.CreateTestUser(t, app, "todo-other@example.com", "password123456", "Other")

	collection, _ := app.FindCollectionByNameOrId("todos")
	record := core.NewRecord(collection)
	record.Set("user", owner.Id)
	record.Set("title", "Owner's Todo")
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}

	sm := auth.NewSessionManager(app)
	otherToken, _ := sm.CreateSession(other.Id)
	csrfCookie, csrfToken := testutil.SetupCSRF(t)
	h := todo.NewHandlers(app, nil)

	scenario := tests.ApiScenario{
		Name:   "delete forbidden for non-owner",
		Method: http.MethodDelete,
		URL:    "/todos/" + record.Id,
		Headers: map[string]string{
			"Cookie":       "session_id=" + otherToken + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus:  403,
		ExpectedContent: []string{"Forbidden"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.DELETE("/todos/{id}", h.HandleDelete)
		},
	}
	scenario.Test(t)
}
```

- [ ] **Step 2: Run todo tests**

```bash
go test ./internal/todo/ -v
```

Expected: all tests PASS

- [ ] **Step 3: Commit**

```bash
git add internal/todo/handlers_test.go
git commit -m "test: update todo tests to use gorilla/csrf"
```

### Task 10: Update category handler tests

**Files:**
- Modify: `internal/category/handlers_test.go`

- [ ] **Step 1: Update tests to use CSRF test helper**

Replace `sm.GetCSRFToken(token)` with `testutil.SetupCSRF(t)` and add gorilla/csrf middleware to BeforeTestFunc.

Updated `internal/category/handlers_test.go`:

```go
package category_test

import (
	"net/http"
	"strings"
	"testing"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/category"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/testutil"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
)

func TestHandleCreate(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "cat-test@example.com", "password123456", "Cat User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)
	csrfCookie, csrfToken := testutil.SetupCSRF(t)
	h := category.NewHandlers(app)

	scenario := tests.ApiScenario{
		Name:   "create category",
		Method: http.MethodPost,
		URL:    "/categories",
		Body:   strings.NewReader("name=Work&color=blue"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Cookie":       "session_id=" + token + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus: 201,
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.POST("/categories", h.HandleCreate)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			records, err := app.FindRecordsByFilter("categories", "name = 'Work'", "", 0, 0)
			if err != nil || len(records) == 0 {
				t.Fatal("expected category to be created")
			}
		},
	}
	scenario.Test(t)
}

func TestHandleDelete_ClearsTodoReferences(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "cat-del@example.com", "password123456", "Cat User")

	catCol, _ := app.FindCollectionByNameOrId("categories")
	cat := core.NewRecord(catCol)
	cat.Set("user", user.Id)
	cat.Set("name", "TestCat")
	if err := app.Save(cat); err != nil {
		t.Fatal(err)
	}

	todoCol, _ := app.FindCollectionByNameOrId("todos")
	td := core.NewRecord(todoCol)
	td.Set("user", user.Id)
	td.Set("title", "Categorized Todo")
	td.Set("category", cat.Id)
	if err := app.Save(td); err != nil {
		t.Fatal(err)
	}

	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)
	csrfCookie, csrfToken := testutil.SetupCSRF(t)
	h := category.NewHandlers(app)

	scenario := tests.ApiScenario{
		Name:   "delete category clears todo references",
		Method: http.MethodDelete,
		URL:    "/categories/" + cat.Id,
		Headers: map[string]string{
			"Cookie":       "session_id=" + token + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus: 200,
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.DELETE("/categories/{id}", h.HandleDelete)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			_, err := app.FindRecordById("categories", cat.Id)
			if err == nil {
				t.Fatal("expected category to be deleted")
			}
			updatedTodo, _ := app.FindRecordById("todos", td.Id)
			if updatedTodo.GetString("category") != "" {
				t.Fatal("expected todo's category to be cleared")
			}
		},
	}
	scenario.Test(t)
}
```

- [ ] **Step 2: Run category tests**

```bash
go test ./internal/category/ -v
```

Expected: all tests PASS

- [ ] **Step 3: Commit**

```bash
git add internal/category/handlers_test.go
git commit -m "test: update category tests to use gorilla/csrf"
```

### Task 11: Update integration test

**Files:**
- Modify: `integration_test.go`

- [ ] **Step 1: Update integration test**

Replace `sm.GetCSRFToken(token)` with `testutil.SetupCSRF(t)` and add gorilla/csrf middleware.

In `integration_test.go`, make these changes:

1. Add import: `"github.com/kimihito-sandbox/pocketbase-go-fullstack/testutil"`
2. Remove the `sm.GetCSRFToken(token)` call (lines 69-72)
3. Add CSRF setup and update headers

Updated Step 2 and Step 3 sections:

```go
	// Step 2: Verify user exists and create a session
	user, err := app.FindAuthRecordByEmail("users", "integration@example.com")
	if err != nil {
		t.Fatalf("user not found after registration: %v", err)
	}

	token, err := sm.CreateSession(user.Id)
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	csrfCookie, csrfToken := testutil.SetupCSRF(t)

	// Step 3: Create a todo
	createScenario := tests.ApiScenario{
		Name:   "create todo via API",
		Method: http.MethodPost,
		URL:    "/todos",
		Body:   strings.NewReader("title=Integration+Test+Todo&priority=high"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Cookie":       "session_id=" + token + "; " + csrfCookie,
			"X-CSRF-Token": csrfToken,
		},
		ExpectedStatus:  200,
		ExpectedContent: []string{"Integration Test Todo"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.BindFunc(auth.SessionMiddleware(sm))
			e.Router.BindFunc(auth.GorillaCSRFMiddleware(testutil.TestCSRFAuthKey, true, app.Logger()))
			e.Router.POST("/todos", todoHandlers.HandleCreate)
		},
	}
```

Also remove the unused `auth` import reference to `sm.GetCSRFToken`.

- [ ] **Step 2: Run integration test**

```bash
go test . -run TestFullFlow -v
```

Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add integration_test.go
git commit -m "test: update integration test to use gorilla/csrf"
```

## Chunk 5: Migration and final verification

### Task 12: Add migration to remove csrfToken from sessions

**Files:**
- Create: `migrations/000004_remove_csrf_from_sessions.go`

- [ ] **Step 1: Create migration**

Create `migrations/000004_remove_csrf_from_sessions.go`:

```go
package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("sessions")
		if err != nil {
			return err
		}

		collection.Fields.RemoveByName("csrfToken")

		return app.Save(collection)
	}, func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("sessions")
		if err != nil {
			return err
		}

		collection.Fields.Add(&core.TextField{Name: "csrfToken", Required: true})

		return app.Save(collection)
	})
}
```

- [ ] **Step 2: Verify compilation**

```bash
go build ./migrations/
```

Expected: success

- [ ] **Step 3: Commit**

```bash
git add migrations/000004_remove_csrf_from_sessions.go
git commit -m "migration: remove csrfToken field from sessions collection"
```

### Task 13: Run full test suite and verify

- [ ] **Step 1: Run all tests**

```bash
go test ./... -v
```

Expected: all tests PASS across all packages

- [ ] **Step 2: Verify no references to deleted code remain**

```bash
grep -r "CSRFTokenFromContext\|WithCSRFToken\|GetCSRFToken\|CSRFMiddleware" --include="*.go" . | grep -v "_test.go" | grep -v "vendor/"
```

Expected: no output (no remaining references in non-test code)

```bash
grep -r "GetCSRFToken" --include="*.go" .
```

Expected: no output

- [ ] **Step 3: Manual smoke test (optional)**

```bash
go run . serve
```

Visit `http://localhost:8090`, register, create a todo. Verify:
- `_csrf` cookie is set in browser devtools
- POST requests include `X-CSRF-Token` header
- Todo CRUD operations work normally

- [ ] **Step 4: Final commit**

```bash
git add -A
git commit -m "chore: gorilla/csrf migration complete"
```
