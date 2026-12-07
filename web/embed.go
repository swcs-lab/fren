// Package web meng-embed hasil build Vite (web/dist) ke binary Go.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
