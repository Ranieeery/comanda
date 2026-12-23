// Package web carries the front end built by Vite into the binary.
package web

import (
	"embed"
	"io/fs"
)

// dist only has a placeholder until "npm run build", so the Go code compiles without Node.
//
//go:embed all:dist
var dist embed.FS

func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the name above is a constant
	}
	return files
}
