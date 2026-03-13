package auth_test

import (
	"net/http"
	"strings"
	"testing"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/testutil"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
)

func TestHandleLogin_Success(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	testutil.CreateTestUser(t, app, "handler-login@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)
	h := auth.NewHandlers(sm, app, nil)

	scenario := tests.ApiScenario{
		Name:   "successful login sets cookie and redirects",
		Method: http.MethodPost,
		URL:    "/login",
		Body:   strings.NewReader("email=handler-login@example.com&password=password123456"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		},
		ExpectedStatus: 200,
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.POST("/login", h.HandleLogin)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if res.Header.Get("HX-Redirect") != "/todos" {
				t.Fatalf("expected HX-Redirect /todos, got %q", res.Header.Get("HX-Redirect"))
			}
			var found bool
			for _, c := range res.Cookies() {
				if c.Name == "session_id" && c.Value != "" {
					found = true
				}
			}
			if !found {
				t.Fatal("expected session_id cookie")
			}
		},
	}
	scenario.Test(t)
}

func TestHandleLogin_InvalidPassword(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	testutil.CreateTestUser(t, app, "handler-login2@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)
	h := auth.NewHandlers(sm, app, nil)

	scenario := tests.ApiScenario{
		Name:   "invalid password returns error",
		Method: http.MethodPost,
		URL:    "/login",
		Body:   strings.NewReader("email=handler-login2@example.com&password=wrongpassword"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		},
		ExpectedStatus:  200,
		ExpectedContent: []string{"alert-error"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.POST("/login", h.HandleLogin)
		},
	}
	scenario.Test(t)
}

func TestHandleRegister_Success(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	sm := auth.NewSessionManager(app)
	h := auth.NewHandlers(sm, app, nil)

	scenario := tests.ApiScenario{
		Name:   "successful registration sets cookie and redirects",
		Method: http.MethodPost,
		URL:    "/register",
		Body:   strings.NewReader("name=New+User&email=new-user@example.com&password=password123456&passwordConfirm=password123456"),
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		},
		ExpectedStatus: 200,
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			return app
		},
		DisableTestAppCleanup: true,
		BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
			e.Router.POST("/register", h.HandleRegister)
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if res.Header.Get("HX-Redirect") != "/todos" {
				t.Fatalf("expected HX-Redirect /todos, got %q", res.Header.Get("HX-Redirect"))
			}
		},
	}
	scenario.Test(t)
}
