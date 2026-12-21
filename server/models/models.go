// Package models ships the unified model catalog (under catalog/) and the
// cognitive level grids (one JSON file per tool or tool__provider pair).
// The catalog files are read by domain.LoadInstanceCatalog and the grid files
// by domain.parseModelFile.
package models

import "embed"

// FS holds the shipped model catalog and cognitive level grid files.
//
//go:embed *.json catalog/*.json
var FS embed.FS
