package auth

import (
	"net/http"

	"github.com/olivere/vite"
	"github.com/pocketbase/pocketbase/core"

	authTemplates "github.com/kimihito-sandbox/pocketbase-go-fullstack/templates/auth"
)

type Handlers struct {
	sm           *SessionManager
	app          core.App
	viteFragment *vite.Fragment
}

func NewHandlers(sm *SessionManager, app core.App, vf *vite.Fragment) *Handlers {
	return &Handlers{sm: sm, app: app, viteFragment: vf}
}

func (h *Handlers) HandleLoginPage(e *core.RequestEvent) error {
	return authTemplates.LoginPage(h.viteFragment, "").Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleLogin(e *core.RequestEvent) error {
	if err := e.Request.ParseForm(); err != nil {
		return authTemplates.LoginError("リクエストの処理に失敗しました").Render(e.Request.Context(), e.Response)
	}

	email := e.Request.FormValue("email")
	password := e.Request.FormValue("password")

	record, err := h.app.FindAuthRecordByEmail("users", email)
	if err != nil || !record.ValidatePassword(password) {
		return authTemplates.LoginError("メールアドレスまたはパスワードが正しくありません").Render(e.Request.Context(), e.Response)
	}

	token, err := h.sm.CreateSession(record.Id)
	if err != nil {
		return authTemplates.LoginError("ログインに失敗しました").Render(e.Request.Context(), e.Response)
	}

	SetSessionCookie(e.Response, token)
	e.Response.Header().Set("HX-Redirect", "/todos")
	return nil
}

func (h *Handlers) HandleRegisterPage(e *core.RequestEvent) error {
	return authTemplates.RegisterPage(h.viteFragment, "").Render(e.Request.Context(), e.Response)
}

func (h *Handlers) HandleRegister(e *core.RequestEvent) error {
	if err := e.Request.ParseForm(); err != nil {
		return authTemplates.LoginError("リクエストの処理に失敗しました").Render(e.Request.Context(), e.Response)
	}

	name := e.Request.FormValue("name")
	email := e.Request.FormValue("email")
	password := e.Request.FormValue("password")
	passwordConfirm := e.Request.FormValue("passwordConfirm")

	if password != passwordConfirm {
		return authTemplates.LoginError("パスワードが一致しません").Render(e.Request.Context(), e.Response)
	}

	collection, err := h.app.FindCollectionByNameOrId("users")
	if err != nil {
		return authTemplates.LoginError("登録に失敗しました").Render(e.Request.Context(), e.Response)
	}

	record := core.NewRecord(collection)
	record.SetEmail(email)
	record.SetPassword(password)
	record.Set("name", name)

	if err := h.app.Save(record); err != nil {
		return authTemplates.LoginError("登録に失敗しました").Render(e.Request.Context(), e.Response)
	}

	token, err := h.sm.CreateSession(record.Id)
	if err != nil {
		return authTemplates.LoginError("ログインに失敗しました").Render(e.Request.Context(), e.Response)
	}

	SetSessionCookie(e.Response, token)
	e.Response.Header().Set("HX-Redirect", "/todos")
	return nil
}

func (h *Handlers) HandleLogout(e *core.RequestEvent) error {
	cookie, err := e.Request.Cookie(CookieName)
	if err == nil {
		_ = h.sm.DeleteSession(cookie.Value)
	}
	ClearSessionCookie(e.Response)
	return e.Redirect(http.StatusFound, "/login")
}
