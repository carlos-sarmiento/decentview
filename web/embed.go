// Package web embeds the built frontend. Run the frontend build (vite
// build with outDir dist) before building the binary; an empty dist
// placeholder keeps go:embed satisfied during backend-only development.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
