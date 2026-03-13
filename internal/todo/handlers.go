package todo

import (
	"net/http"

	"github.com/olivere/vite"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/dbx"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"
	todoTemplates "github.com/kimihito-sandbox/pocketbase-go-fullstack/templates/todo"
)

type Handlers struct {
	app          core.App
	viteFragment *vite.Fragment
}

func NewHandlers(app core.App, vf *vite.Fragment) *Handlers {
	return &Handlers{app: app, viteFragment: vf}
}

func (h *Handlers) HandleList(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())

	category := e.Request.URL.Query().Get("category")
	sort := e.Request.URL.Query().Get("sort")
	showDone := e.Request.URL.Query().Get("showDone") == "true"

	if sort == "" {
		sort = "created"
	}

	todos := h.fetchTodos(user.Id, category, sort, showDone)
	categories := h.fetchCategories(user.Id)

	return todoTemplates.ListPage(h.viteFragment, user, todos, categories, csrfToken, category, sort, showDone).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleFilter(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())

	category := e.Request.URL.Query().Get("category")
	sort := e.Request.URL.Query().Get("sort")
	showDone := e.Request.URL.Query().Get("showDone") == "true"

	if sort == "" {
		sort = "created"
	}

	todos := h.fetchTodos(user.Id, category, sort, showDone)

	ctx := e.Request.Context()
	for _, t := range todos {
		if err := todoTemplates.Item(t, csrfToken).Render(ctx, e.Response); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handlers) HandleCreate(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())

	if err := e.Request.ParseForm(); err != nil {
		return e.BadRequestError("Invalid request", nil)
	}

	collection, err := h.app.FindCollectionByNameOrId("todos")
	if err != nil {
		return err
	}

	record := core.NewRecord(collection)
	record.Set("user", user.Id)
	record.Set("title", e.Request.FormValue("title"))
	record.Set("description", e.Request.FormValue("description"))
	record.Set("priority", e.Request.FormValue("priority"))
	record.Set("dueDate", e.Request.FormValue("dueDate"))
	record.Set("category", e.Request.FormValue("category"))
	record.Set("done", false)

	if err := h.app.Save(record); err != nil {
		return e.BadRequestError("Failed to create todo", nil)
	}

	e.Response.Header().Set("HX-Trigger", `{"showToast":{"message":"タスクを追加しました","type":"success"},"formReset":""}`)
	return todoTemplates.Item(record, csrfToken).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleToggle(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("todos", id)
	if err != nil {
		return e.NotFoundError("Todo not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	record.Set("done", !record.GetBool("done"))
	if err := h.app.Save(record); err != nil {
		return err
	}

	return todoTemplates.Item(record, csrfToken).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleUpdate(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("todos", id)
	if err != nil {
		return e.NotFoundError("Todo not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	if err := e.Request.ParseForm(); err != nil {
		return e.BadRequestError("Invalid request", nil)
	}

	record.Set("title", e.Request.FormValue("title"))
	record.Set("description", e.Request.FormValue("description"))
	record.Set("priority", e.Request.FormValue("priority"))
	record.Set("dueDate", e.Request.FormValue("dueDate"))
	record.Set("category", e.Request.FormValue("category"))

	if err := h.app.Save(record); err != nil {
		return err
	}

	e.Response.Header().Set("HX-Trigger", `{"showToast":{"message":"タスクを更新しました","type":"success"}}`)
	return todoTemplates.Item(record, csrfToken).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleDelete(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("todos", id)
	if err != nil {
		return e.NotFoundError("Todo not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	if err := h.app.Delete(record); err != nil {
		return err
	}

	e.Response.Header().Set("HX-Trigger", `{"showToast":{"message":"タスクを削除しました","type":"success"}}`)
	e.Response.WriteHeader(http.StatusOK)
	return nil
}

func (h *Handlers) HandleGetItem(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("todos", id)
	if err != nil {
		return e.NotFoundError("Todo not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	return todoTemplates.Item(record, csrfToken).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleEdit(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	csrfToken := shared.CSRFTokenFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("todos", id)
	if err != nil {
		return e.NotFoundError("Todo not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	categories := h.fetchCategories(user.Id)
	return todoTemplates.EditForm(record, categories, csrfToken).Render(e.Request.Context(), e.Response)
}

func (h *Handlers) fetchTodos(userId, categoryFilter, sort string, showDone bool) []*core.Record {
	filter := "user = {:userId}"
	params := dbx.Params{"userId": userId}

	if !showDone {
		filter += " && done = false"
	}
	if categoryFilter != "" {
		filter += " && category = {:category}"
		params["category"] = categoryFilter
	}

	var sortExpr string
	switch sort {
	case "priority":
		sortExpr = "-priority,-created"
	case "dueDate":
		sortExpr = "dueDate,-created"
	default:
		sortExpr = "-created"
	}

	records, _ := h.app.FindRecordsByFilter("todos", filter, sortExpr, 0, 0, params)
	return records
}

func (h *Handlers) fetchCategories(userId string) []*core.Record {
	records, _ := h.app.FindRecordsByFilter("categories", "user = {:userId}", "position", 0, 0, dbx.Params{"userId": userId})
	return records
}
