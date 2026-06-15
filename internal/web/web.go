// Package web holds foundry's embedded templates and static assets so the
// whole application ships as a single self-contained binary.
package web

import "embed"

// FS contains every HTML template and static asset. Modules add page templates
// under templates/pages/ and htmx fragments under templates/partials/.
//
//go:embed all:templates all:static
var FS embed.FS
