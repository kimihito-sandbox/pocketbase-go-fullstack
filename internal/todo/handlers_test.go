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
