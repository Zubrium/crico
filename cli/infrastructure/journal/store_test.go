package journal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStore(t *testing.T) {
	store := Store{}
	dir := t.TempDir()
	path := filepath.Join(dir, "runs", "journal.json")
	_, err := store.Read(path)
	require.Error(t, err)
	require.NoError(t, store.Write(path, []byte("first")))
	require.NoError(t, store.Write(path, []byte("second")))
	data, err := store.Read(path)
	require.NoError(t, err)
	require.Equal(t, "second", string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	require.Error(t, store.Write(filepath.Join(path, "child"), nil))
	// Replacing a directory fails and leaves no temporary files behind.
	require.Error(t, store.Write(filepath.Dir(path), nil))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

type failingFile struct {
	fail   string
	closed bool
}

func (f *failingFile) Write(b []byte) (int, error) {
	if f.fail == "write" {
		return 0, errors.New("write")
	}
	return len(b), nil
}
func (f *failingFile) Sync() error {
	if f.fail == "sync" {
		return errors.New("sync")
	}
	return nil
}
func (f *failingFile) Close() error {
	f.closed = true
	if f.fail == "close" {
		return errors.New("close")
	}
	return nil
}
func TestWriteAndSync(t *testing.T) {
	for _, fail := range []string{"", "write", "sync", "close"} {
		t.Run(fail, func(t *testing.T) {
			f := &failingFile{fail: fail}
			err := writeAndSync(f, []byte("data"))
			if fail == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			require.True(t, f.closed)
		})
	}
}
