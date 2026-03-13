package main

import (
	"flag"
	"io/fs"
	"log"
	"os"

	"github.com/olivere/vite"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/templates/layouts"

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

		se.Router.GET("/", func(re *core.RequestEvent) error {
			return layouts.Base(viteFragment, "ToDo App").Render(re.Request.Context(), re.Response)
		})

		return se.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
