//go:build !production

package main

import (
	"embed"
	"io/fs"
)

func assets() fs.FS {
	return embed.FS{}
}
