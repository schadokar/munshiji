// Package packs embeds the shipped market packs.
package packs

import _ "embed"

//go:embed in.yaml
var In []byte
