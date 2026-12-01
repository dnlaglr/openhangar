//go:build production

package main

import (
	"io/fs"

	"github.com/dnlaglr/openhangar/frontend"
)

func assets() fs.FS {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		panic(err)
	}

	return dist
}
