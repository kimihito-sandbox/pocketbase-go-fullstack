package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		categoriesCollection, err := app.FindCollectionByNameOrId("categories")
		if err != nil {
			return err
		}

		collection := core.NewBaseCollection("todos")

		collection.Fields.Add(
			&core.RelationField{
				Name:          "user",
				CollectionId:  "_pb_users_auth_",
				Required:      true,
				CascadeDelete: true,
			},
			&core.TextField{Name: "title", Required: true},
			&core.TextField{Name: "description"},
			&core.BoolField{Name: "done"},
			&core.SelectField{Name: "priority", Values: []string{"low", "medium", "high"}},
			&core.DateField{Name: "dueDate"},
			&core.RelationField{Name: "category", CollectionId: categoriesCollection.Id},
			&core.NumberField{Name: "position"},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)

		rule := "user = @request.auth.id"
		collection.ListRule = &rule
		collection.ViewRule = &rule
		collection.CreateRule = &rule
		collection.UpdateRule = &rule
		collection.DeleteRule = &rule

		return app.Save(collection)
	}, func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("todos")
		if err != nil {
			return err
		}
		return app.Delete(collection)
	})
}
