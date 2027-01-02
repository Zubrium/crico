//go:build linux || darwin

package coreconfig

import (
	"os"
	"path/filepath"
	"syscall"
)

func lockFile(f *os.File) error   { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) }
func unlockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }
func replaceJournal(src, dst string) error {
	if e := os.Rename(src, dst); e != nil {
		return e
	}
	dir, e := os.Open(filepath.Dir(dst))
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
