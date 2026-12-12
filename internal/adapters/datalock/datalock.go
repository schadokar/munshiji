// Package datalock keeps two munshiji processes off one data folder (D-060). The OS drops the
// lock when the process dies, so a crash can never leave the folder locked.
package datalock

import (
	"fmt"
	"os"
	"path/filepath"
)

type Lock struct{ f *os.File }

// Acquire takes an exclusive lock on <dir>/munshiji.lock without waiting.
func Acquire(dir string) (*Lock, error) {
	f, err := os.OpenFile(filepath.Join(dir, "munshiji.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("another munshiji is already using %s", dir)
	}
	return &Lock{f}, nil
}

// Release drops the lock; closing the file releases it on every OS.
func (l *Lock) Release() error { return l.f.Close() }
