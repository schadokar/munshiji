// Package config reads environment settings (C-4).
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	DataDir string
	Addr    string
}

// DefaultDir is <user config dir>/munshiji, where the location pointer always lives (D-137).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "munshiji"), nil
}

// Locked reports that MUNSHIJI_DATA_DIR fixes the data folder, so the UI cannot move it.
func Locked() bool { return os.Getenv("MUNSHIJI_DATA_DIR") != "" }

// Load reads MUNSHIJI_ADDR and picks the data dir: MUNSHIJI_DATA_DIR, else the `location`
// pointer file, else the default. It creates the data dir if missing.
func Load() (Config, error) {
	c := Config{DataDir: os.Getenv("MUNSHIJI_DATA_DIR"), Addr: os.Getenv("MUNSHIJI_ADDR")}
	def, err := DefaultDir()
	if err != nil {
		return c, err
	}
	if c.DataDir == "" {
		c.DataDir = def
		pointer := filepath.Join(def, "location")
		if b, err := os.ReadFile(pointer); err == nil {
			c.DataDir = strings.TrimSpace(string(b))
			if !filepath.IsAbs(c.DataDir) {
				return c, fmt.Errorf("%s must hold one absolute path, found %q", pointer, c.DataDir)
			}
		} else if !os.IsNotExist(err) {
			return c, err
		}
	}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:7070"
	}
	return c, os.MkdirAll(c.DataDir, 0o700)
}

// SetLocation records dir as the data folder. Moving back to the default removes the pointer.
// The file is written aside and renamed, so a crash never leaves half a path.
func SetLocation(dir string) error {
	def, err := DefaultDir()
	if err != nil {
		return err
	}
	pointer := filepath.Join(def, "location")
	if dir == def {
		if err := os.Remove(pointer); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(def, 0o700); err != nil {
		return err
	}
	tmp := pointer + ".tmp"
	if err := os.WriteFile(tmp, []byte(dir+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, pointer)
}
