// Package schemas embeds the SQLite schema.
package schemas

import _ "embed"

//go:embed schema.sql
var Schema string
