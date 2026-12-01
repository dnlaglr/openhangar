//go:build production

package frontend

import "embed"

//go:embed all:dist
var Dist embed.FS
