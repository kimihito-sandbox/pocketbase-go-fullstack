package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		collection := core.NewBaseCollection("sessions")

		collection.Fields.Add(
			&core.TextField{Name: "token", Required: true},
			&core.RelationField{
				Name:          "user",
				CollectionId:  "_pb_users_auth_",
				Required:      true,
				CascadeDelete: true,
			},
			&core.DateField{Name: "expiresAt", Required: true},
			&core.TextField{Name: "csrfToken", Required: true},
		)

		collection.AddIndex("idx_sessions_token", true, "`token`", "")
		collection.AddIndex("idx_sessions_user", false, "`user`", "")
		collection.AddIndex("idx_sessions_expiresAt", false, "`expiresAt`", "")

		return app.Save(collection)
	}, func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("sessions")
		if err != nil {
			return err
		}
		return app.Delete(collection)
	})
}
