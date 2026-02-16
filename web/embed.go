package web

import "embed"

//go:embed templates/*.html templates/partials/*.html
var TemplateFS embed.FS

//go:embed static/css/*.css
var StaticFS embed.FS
