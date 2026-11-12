package missions

import (
	"embed"

	"bd2server/internal/common/i18n"
)

//go:embed lang/*.json
var langFiles embed.FS

var texts = func() *i18n.Catalog {
	catalog, err := i18n.Load(langFiles, "lang")
	if err != nil {
		panic(err)
	}
	return catalog
}()
