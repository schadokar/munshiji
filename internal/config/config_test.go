package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_T0_02_DataDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MUNSHIJI_DATA_DIR", "")
	t.Setenv("MUNSHIJI_ADDR", "")

	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "munshiji"); c.DataDir != want {
		t.Fatalf("DataDir = %q, want %q", c.DataDir, want)
	}
	if c.Addr != "127.0.0.1:7070" {
		t.Fatalf("Addr = %q", c.Addr)
	}
	if st, err := os.Stat(c.DataDir); err != nil || !st.IsDir() {
		t.Fatalf("default dir not created: %v", err)
	}

	custom := filepath.Join(t.TempDir(), "a", "b")
	t.Setenv("MUNSHIJI_DATA_DIR", custom)
	t.Setenv("MUNSHIJI_ADDR", "127.0.0.1:9999")
	c, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != custom || c.Addr != "127.0.0.1:9999" {
		t.Fatalf("got %+v", c)
	}
	if st, err := os.Stat(custom); err != nil || !st.IsDir() {
		t.Fatalf("custom dir not created: %v", err)
	}
}
