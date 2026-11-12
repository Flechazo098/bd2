package release

import (
	"bd2server/internal/common/i18n"
	"embed"
)

//go:embed lang/*.json
var languageFiles embed.FS

var texts = func() *i18n.Catalog {
	catalog, err := i18n.Load(languageFiles, "lang")
	if err != nil {
		panic(err)
	}
	return catalog
}()
