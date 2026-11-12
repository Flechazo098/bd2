package sourcetools

import (
	"embed"
	"sync"

	"bd2server/internal/common/i18n"
)

//go:embed lang/*.json
var diffLanguages embed.FS

var loadDiffLanguages = sync.OnceValues(func() (*i18n.Catalog, error) {
	return i18n.Load(diffLanguages, "lang")
})

type diffText func(string, ...any) string
