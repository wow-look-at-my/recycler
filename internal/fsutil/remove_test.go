package fsutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The lengths RemoveAll reports add up to what TreeSize measured, so a progress bar ends full.
func TestRemoveAllReportsEveryFileItRemoves(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tree")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "a", "b"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "one"), []byte("12345"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a", "two"), []byte("123"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a", "b", "three"), nil, 0o644))
	require.NoError(t, os.Symlink("nowhere", filepath.Join(root, "a", "link")))
	want := TreeSize(root)

	var calls int
	var got int64
	require.NoError(t, RemoveAll(root, func(n int64) { calls++; got += n }))
	assert.NoDirExists(t, root)
	assert.Equal(t, want, got)
	assert.Equal(t, 4, calls, "one report for each file, and none for a directory")

	require.NoError(t, RemoveAll(root, func(int64) { t.Error("nothing was left to remove") }))
}

func TestRemoveAllOfOneFileReportsItsLength(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	require.NoError(t, os.WriteFile(file, []byte("abc"), 0o644))
	var got int64
	require.NoError(t, RemoveAll(file, func(n int64) { got += n }))
	assert.Equal(t, int64(3), got)
	assert.NoFileExists(t, file)
}

func TestRemoveAllWithNoReportRemovesTheTree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tree")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "a"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a", "f"), []byte("x"), 0o644))
	require.NoError(t, RemoveAll(root, nil))
	assert.NoDirExists(t, root)
}

// A directory the walk cannot empty still goes: os.RemoveAll takes over.
func TestRemoveAllGetsThroughADirectoryItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every directory")
	}
	root := filepath.Join(t.TempDir(), "tree")
	locked := filepath.Join(root, "locked")
	require.NoError(t, os.MkdirAll(locked, 0o755))
	require.NoError(t, os.Chmod(locked, 0o300))
	t.Cleanup(func() { os.Chmod(locked, 0o700) })

	require.NoError(t, RemoveAll(root, func(int64) {}))
	assert.NoDirExists(t, root)
}
