package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/olivere/vite"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/category"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/shared"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/todo"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"
)

func main() {
	app := pocketbase.New()
	isDev := flag.Bool("dev", false, "enable development mode")

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		var viteFS fs.FS
		if *isDev {
			viteFS = os.DirFS("frontend")
		} else {
			sub, err := fs.Sub(distFS, "frontend/dist")
			if err != nil {
				return err
			}
			viteFS = sub
		}

		viteFragment, err := vite.HTMLFragment(vite.Config{
			FS:           viteFS,
			IsDev:        *isDev,
			ViteEntry:    "src/main.ts",
			ViteURL:      "http://localhost:5173",
			ViteTemplate: vite.VanillaTs,
		})
		if err != nil {
			return err
		}

		sm := auth.NewSessionManager(app)
		authHandlers := auth.NewHandlers(sm, app, viteFragment)
		todoHandlers := todo.NewHandlers(app, viteFragment)
		catHandlers := category.NewHandlers(app)

		// Global session middleware
		se.Router.BindFunc(auth.SessionMiddleware(sm))

		// Root redirect
		se.Router.GET("/", func(e *core.RequestEvent) error {
			if shared.UserFromContext(e.Request.Context()) != nil {
				return e.Redirect(http.StatusFound, "/todos")
			}
			return e.Redirect(http.StatusFound, "/login")
		})

		// Auth routes (redirect if already authenticated)
		authGroup := se.Router.Group("")
		authGroup.BindFunc(auth.RedirectIfAuth)
		authGroup.GET("/login", authHandlers.HandleLoginPage)
		authGroup.POST("/login", authHandlers.HandleLogin)
		authGroup.GET("/register", authHandlers.HandleRegisterPage)
		authGroup.POST("/register", authHandlers.HandleRegister)

		// Logout
		se.Router.POST("/logout", authHandlers.HandleLogout)

		// Protected routes (require authentication)
		protected := se.Router.Group("")
		protected.BindFunc(auth.RequireAuth)

		// Todo routes
		protected.GET("/todos", todoHandlers.HandleList)
		protected.GET("/todos/filter", todoHandlers.HandleFilter)

		// Todo routes with CSRF
		protectedCSRF := protected.Group("")
		protectedCSRF.BindFunc(auth.CSRFMiddleware)
		protectedCSRF.POST("/todos", todoHandlers.HandleCreate)
		protectedCSRF.PATCH("/todos/{id}/toggle", todoHandlers.HandleToggle)
		protectedCSRF.PUT("/todos/{id}", todoHandlers.HandleUpdate)
		protectedCSRF.DELETE("/todos/{id}", todoHandlers.HandleDelete)
		protected.GET("/todos/{id}", todoHandlers.HandleGetItem)
		protected.GET("/todos/{id}/edit", todoHandlers.HandleEdit)

		// Category routes
		protected.GET("/categories", catHandlers.HandleList)
		protectedCSRF.POST("/categories", catHandlers.HandleCreate)
		protectedCSRF.DELETE("/categories/{id}", catHandlers.HandleDelete)

		return se.Next()
	})

	// Session cleanup cron
	app.Cron().Add("session-cleanup", "0 * * * *", func() {
		sm := auth.NewSessionManager(app)
		if err := sm.CleanupExpired(); err != nil {
			app.Logger().Error("session cleanup failed", "error", err)
		}
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
