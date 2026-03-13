package category

import (
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/dbx"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"
)

type Handlers struct {
	app core.App
}

func NewHandlers(app core.App) *Handlers {
	return &Handlers{app: app}
}

func (h *Handlers) HandleList(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	categories, _ := h.app.FindRecordsByFilter("categories", "user = {:userId}", "position", 0, 0, dbx.Params{"userId": user.Id})

	e.Response.Header().Set("Content-Type", "application/json")
	result := "["
	for i, cat := range categories {
		if i > 0 {
			result += ","
		}
		result += `{"id":"` + cat.Id + `","name":"` + cat.GetString("name") + `","color":"` + cat.GetString("color") + `"}`
	}
	result += "]"
	_, err := e.Response.Write([]byte(result))
	return err
}

func (h *Handlers) HandleCreate(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())

	if err := e.Request.ParseForm(); err != nil {
		return e.BadRequestError("Invalid request", nil)
	}

	name := e.Request.FormValue("name")
	color := e.Request.FormValue("color")

	if name == "" {
		return e.BadRequestError("Name is required", nil)
	}

	collection, err := h.app.FindCollectionByNameOrId("categories")
	if err != nil {
		return err
	}

	record := core.NewRecord(collection)
	record.Set("user", user.Id)
	record.Set("name", name)
	record.Set("color", color)

	// Get next position
	existing, _ := h.app.FindRecordsByFilter("categories", "user = {:userId}", "-position", 1, 0, dbx.Params{"userId": user.Id})
	if len(existing) > 0 {
		record.Set("position", existing[0].GetFloat("position")+1)
	} else {
		record.Set("position", 0)
	}

	if err := h.app.Save(record); err != nil {
		return e.BadRequestError("Failed to create category", nil)
	}

	e.Response.Header().Set("HX-Trigger", `{"showToast":{"message":"カテゴリを追加しました","type":"success"}}`)
	e.Response.WriteHeader(http.StatusCreated)
	return nil
}

func (h *Handlers) HandleDelete(e *core.RequestEvent) error {
	user := shared.UserFromContext(e.Request.Context())
	id := e.Request.PathValue("id")

	record, err := h.app.FindRecordById("categories", id)
	if err != nil {
		return e.NotFoundError("Category not found", nil)
	}
	if record.GetString("user") != user.Id {
		return e.ForbiddenError("Forbidden", nil)
	}

	// Clear category reference from associated todos
	todos, _ := h.app.FindRecordsByFilter("todos", "category = {:catId}", "", 0, 0, dbx.Params{"catId": id})
	for _, t := range todos {
		t.Set("category", "")
		_ = h.app.Save(t)
	}

	if err := h.app.Delete(record); err != nil {
		return err
	}

	e.Response.Header().Set("HX-Trigger", `{"showToast":{"message":"カテゴリを削除しました","type":"success"}}`)
	e.Response.WriteHeader(http.StatusOK)
	return nil
}
