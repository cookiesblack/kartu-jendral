// Package web menanam hasil build frontend ke dalam binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Dist adalah isi web/dist. Sebelum frontend dibangun isinya kosong.
func Dist() fs.FS {
	dist, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // tidak mungkin: folder dist selalu ditanam
	}
	return dist
}
