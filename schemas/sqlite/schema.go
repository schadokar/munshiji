// Package schemas embeds the SQLite schema and the demo data.
package schemas

import _ "embed"

//go:embed schema.sql
var Schema string

//go:embed demo.sql
var Demo string
