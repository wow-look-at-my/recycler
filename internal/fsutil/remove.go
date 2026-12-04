// remove.go holds RemoveAll.

package fsutil

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// removeBatch is how many directory entries one read takes.
const removeBatch = 1024

// RemoveAll removes path and everything under it. It tells freed the length of
// each file as that file goes, so the sum is what [TreeSize] measured. A nil
// freed is [os.RemoveAll].
func RemoveAll(path string, freed func(int64)) error {
	if freed == nil {
		return os.RemoveAll(path)
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		freed(info.Size())
		return nil
	}
	if removeDir(path, freed) == nil {
		return nil
	}
	// os.RemoveAll gets through a tree this walk cannot: a path too long to name is one.
	return os.RemoveAll(path)
}

// removeDir empties dir one batch of entries at a time, and then removes it.
func removeDir(dir string, freed func(int64)) error {
	for {
		f, err := os.Open(dir)
		if err != nil {
			return err
		}
		entries, err := f.ReadDir(removeBatch)
		f.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if len(entries) == 0 {
			break
		}
		for _, entry := range entries {
			if err := RemoveAll(filepath.Join(dir, entry.Name()), freed); err != nil {
				return err
			}
		}
	}
	return os.Remove(dir)
}
