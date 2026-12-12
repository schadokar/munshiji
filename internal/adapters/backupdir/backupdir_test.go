package backupdir

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestFS_WriteListRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups") // created on first write
	fs := FS{}
	path, err := fs.Write(dir, "munshiji-20270101-090000.zip", func(w io.Writer) error { _, err := w.Write([]byte("zip")); return err })
	if err != nil || path != filepath.Join(dir, "munshiji-20270101-090000.zip") {
		t.Fatalf("path = %q, %v", path, err)
	}
	if _, err := os.Stat(path + ".part"); err == nil {
		t.Fatal(".part file left behind")
	}
	// a failed write leaves nothing, not even the .part file
	if _, err := fs.Write(dir, "munshiji-20270102-090000.zip", func(io.Writer) error { return io.ErrUnexpectedEOF }); err == nil {
		t.Fatal("failed write reported success")
	}
	for _, other := range []string{"notes.txt", "munshiji-pre-restore-20270101-090000.zip", "munshiji-20270103-090000.zip.part"} {
		os.WriteFile(filepath.Join(dir, other), nil, 0o600)
	}
	os.WriteFile(filepath.Join(dir, "munshiji-20260101-090000.zip"), nil, 0o600)
	names, err := fs.List(dir)
	if err != nil || len(names) != 2 || names[0] != "munshiji-20260101-090000.zip" || names[1] != "munshiji-20270101-090000.zip" {
		t.Fatalf("list = %v, %v", names, err)
	}
	// ListAll adds the pre-restore snapshots (for display); retention still counts only List
	all, _ := fs.ListAll(dir)
	if len(all) != 3 || all[2] != "munshiji-pre-restore-20270101-090000.zip" {
		t.Errorf("ListAll = %v", all)
	}
	if err := fs.Remove(dir, "notes.txt"); err == nil {
		t.Fatal("removed a file outside the backup pattern")
	}
	if err := fs.Remove(dir, names[0]); err != nil {
		t.Fatal(err)
	}
	if names, _ := fs.List(filepath.Join(dir, "missing")); len(names) != 0 {
		t.Fatalf("missing dir = %v", names)
	}
}
