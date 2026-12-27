package config

import (
	"os"
	"path/filepath"
	"strings"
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

// T-88.1: env > pointer > default; a relative pointer is an error naming the file.
func TestLoad_T88_1_Pointer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MUNSHIJI_DATA_DIR", "")
	def, _ := DefaultDir()
	target := filepath.Join(t.TempDir(), "data", "here")

	if err := SetLocation(target); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.DataDir != target {
		t.Fatalf("pointer: %q %v", c.DataDir, err)
	}
	if st, err := os.Stat(target); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("pointer target not created 0700: %v", err)
	}
	envDir := t.TempDir()
	t.Setenv("MUNSHIJI_DATA_DIR", envDir)
	if c, _ := Load(); c.DataDir != envDir || !Locked() {
		t.Fatalf("env: %q locked=%v", c.DataDir, Locked())
	}
	t.Setenv("MUNSHIJI_DATA_DIR", "")

	os.WriteFile(filepath.Join(def, "location"), []byte("relative/dir"), 0o600)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), filepath.Join(def, "location")) {
		t.Fatalf("relative pointer: %v", err)
	}

	if err := SetLocation(def); err != nil { // back to the default clears the pointer
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(def, "location")); !os.IsNotExist(err) {
		t.Fatalf("pointer left behind: %v", err)
	}
	if c, _ := Load(); c.DataDir != def {
		t.Fatalf("default: %q", c.DataDir)
	}
}
