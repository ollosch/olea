package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		catalog, err := app.FindCollectionByNameOrId("catalog")
		if err != nil {
			return err
		}
		catalog.Fields.Add(&core.TextField{Name: "sphere", Max: 1000}, &core.TextField{Name: "book_source", Max: 1000})
		return app.Save(catalog)
	}, func(app core.App) error {
		catalog, err := app.FindCollectionByNameOrId("catalog")
		if err != nil {
			return err
		}
		catalog.Fields.RemoveByName("sphere")
		catalog.Fields.RemoveByName("book_source")
		return app.Save(catalog)
	})
}
