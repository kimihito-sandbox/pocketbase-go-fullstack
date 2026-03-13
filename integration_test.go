package main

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

func newTestApp(t *testing.T) *tests.TestApp {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestFullFlow_RegisterCreateTodo(t *testing.T) {
	app := newTestApp(t)
	defer app.Cleanup()

	sm := auth.NewSessionManager(app)
	authHandlers := auth.NewHandlers(sm, app, nil)
	todoHandlers := todo.NewHandlers(app, nil)

	// Step 1: Register a new user
	registerScenario := tests.ApiScenario{
		Name:   "register new user",
		Method: http.MethodPost,
		URL:    "/register",
		Body:   strings.NewReader("name=Integration+User&email=integration@example.com&password=password123456&passwordConfirm=password123456"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		},
		ExpectedStatus: 200,
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.POST("/register", authHandlers.HandleRegister)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if res.Header.Get("HX-Redirect") != "/todos" {
				t.Fatalf("expected redirect to /todos, got %q", res.Header.Get("HX-Redirect"))
			}
		},
	}
	registerScenario.Test(t)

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
	createScenario.Test(t)

	// Step 4: Verify todo exists in DB
	records, err := app.FindRecordsByFilter("todos", "title = 'Integration Test Todo' && user = {:userId}", "", 0, 0, map[string]any{"userId": user.Id})
	if err != nil || len(records) == 0 {
		t.Fatal("todo not found in DB after creation")
	}
	if records[0].GetString("priority") != "high" {
		t.Fatalf("expected priority high, got %s", records[0].GetString("priority"))
	}
}
