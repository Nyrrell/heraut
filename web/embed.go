// Package web holds the built web client (web/dist, made by `make
// web-build`), embedded in the binary. Without a build, dist only holds
// .gitkeep and heraut serves a placeholder page instead.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built client, rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a valid constant path
	}
	return sub
}
