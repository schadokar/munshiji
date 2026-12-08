// Package config reads environment settings (C-4).
package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	DataDir string
	Addr    string
}

// Load reads MUNSHIJI_DATA_DIR and MUNSHIJI_ADDR and creates the data dir if missing.
func Load() (Config, error) {
	c := Config{DataDir: os.Getenv("MUNSHIJI_DATA_DIR"), Addr: os.Getenv("MUNSHIJI_ADDR")}
	if c.DataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return c, err
		}
		c.DataDir = filepath.Join(base, "munshiji")
	}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:7070"
	}
	return c, os.MkdirAll(c.DataDir, 0o700)
}
