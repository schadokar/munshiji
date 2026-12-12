// Package backupdir stores backup zips in a folder (D-018). Pointing the folder at Drive or
// iCloud gives off-machine copies with no network code.
package backupdir

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// pattern is the only kind of file listed or removed: scheduled and manual backups.
// Pre-restore snapshots and any other file in the folder are never touched by retention.
var pattern = regexp.MustCompile(`^munshiji-\d{8}-\d{6}\.zip$`)

type FS struct{}

// Write creates dir if needed, writes the file through fill into name+".part", then renames it,
// so a reader never sees a half-written zip.
func (FS) Write(dir, name string, fill func(io.Writer) error) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	part := path + ".part"
	f, err := os.Create(part)
	if err != nil {
		return "", err
	}
	err = fill(f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return "", err
	}
	return path, nil
}

// List returns the backup file names, oldest first (names embed a UTC timestamp, so name order is time order).
func (FS) List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && pattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// snapshotPattern matches the safety snapshot a restore takes first; it is listed but never pruned.
var snapshotPattern = regexp.MustCompile(`^munshiji-pre-restore-\d{8}-\d{6}\.zip$`)

// ListAll is List plus the pre-restore snapshots, oldest first by name, for showing recent files.
func (FS) ListAll(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && (pattern.MatchString(e.Name()) || snapshotPattern.MatchString(e.Name())) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// Remove deletes a backup file; names outside the backup pattern are refused.
func (FS) Remove(dir, name string) error {
	if !pattern.MatchString(name) {
		return fmt.Errorf("%q is not a backup file name", name)
	}
	return os.Remove(filepath.Join(dir, name))
}

// RemoveParts deletes every *.part file in dir: leftovers of a write that was cut short.
func (FS) RemoveParts(dir string) error {
	parts, err := filepath.Glob(filepath.Join(dir, "*.part"))
	if err != nil {
		return err
	}
	for _, p := range parts {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}
