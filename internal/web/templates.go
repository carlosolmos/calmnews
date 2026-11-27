package web

import (
	"embed"
)

//go:embed templates/*.html static/*.css static/fonts/*.woff2
var templatesFS embed.FS

