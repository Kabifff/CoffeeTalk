// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package web holds CoffeeTalk's interface files, built into the program.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static returns the interface files.
func Static() fs.FS {
	sub, _ := fs.Sub(files, "static")
	return sub
}
