package coreconfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	d "github.com/Zubrium/crico/cli/domain/coreconfig"
)

type Journal struct {
	Path string
	lock *os.File
}

func (j *Journal) Lock() error {
	f, e := os.OpenFile(j.Path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	if e = lockFile(f); e != nil {
		f.Close()
		return errors.New("journal is locked")
	}
	j.lock = f
	return nil
}
func (j *Journal) Unlock() error {
	if j.lock == nil {
		return nil
	}
	e := unlockFile(j.lock)
	c := j.lock.Close()
	j.lock = nil
	return errors.Join(e, c)
}
func (j *Journal) Load() (d.Run, error) {
	var r d.Run
	b, e := os.ReadFile(j.Path)
	if errors.Is(e, os.ErrNotExist) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	if json.Unmarshal(b, &r) != nil {
		return r, errors.New("invalid journal")
	}
	return r, nil
}
func (j *Journal) Save(r d.Run) error {
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(j.Path), ".crico-journal-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return replaceJournal(name, j.Path)
}
