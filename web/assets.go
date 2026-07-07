// Package web embeds Cartera's server-rendered templates and static assets.
package web

import "embed"

//go:embed templates
var TemplatesFS embed.FS

//go:embed static
var StaticFS embed.FS
