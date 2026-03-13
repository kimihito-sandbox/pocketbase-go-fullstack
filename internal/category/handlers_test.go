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
