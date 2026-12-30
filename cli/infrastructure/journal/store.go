// Package journal stores run records using atomic file replacement.
package journal

import (
	"os"
	"path/filepath"
)

type Store struct{}

func (Store) Read(path string) ([]byte, error) { return os.ReadFile(path) }
func (Store) Write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".journal-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = writeAndSync(f, data); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type temporaryFile interface {
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

func writeAndSync(f temporaryFile, data []byte) error {
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
