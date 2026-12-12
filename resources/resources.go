// Package resources embeds the view files.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

// Views is the embedded views directory.
var Views, _ = fs.Sub(files, "views") //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
