// Package web встраивает шаблоны и статику в бинарь.
package web

import "embed"

// FS содержит web/templates и web/static.
//
//go:embed templates static
var FS embed.FS
