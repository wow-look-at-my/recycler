package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wow-look-at-my/recycler"
	"github.com/wow-look-at-my/recycler/internal/trash"
)

// isolateTrash points the recycle bin at a temporary directory so the tests never touch.
func isolateTrash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Windows recycle bin is a system location and cannot be redirected for tests")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv(noDaemonEnv, "1")
	// A recycle reads the settings file. The one of the host must not decide what a test deletes.
	isolateState(t)

	// Every volume of the host keeps a trash of its own, which HOME does not move.
	mounts := trash.Mounts
	trash.Mounts = func() []string { return nil }
	t.Cleanup(func() { trash.Mounts = mounts })

	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o700))
	return work
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

// run executes the command line and returns everything it printed.
func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	// Cobra keeps a flag set from one run to the next.
	resetCommands()
	t.Cleanup(resetCommands)

	out := &bytes.Buffer{}
	rootCmd.SetOut(out)
	rootCmd.SetErr(out)
	rootCmd.SetIn(strings.NewReader(stdin))
	rootCmd.SetArgs(args)
	err := rootCmd.Execute()
	return out.String(), err
}

func resetCommands() {
	rootCmd.SetArgs(nil)
	resetFlags(rootCmd)
}

// resetFlags puts every flag of cmd and of each command under it back to its default.
func resetFlags(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		sub.Flags().VisitAll(func(f *pflag.Flag) {
			if s, ok := f.Value.(pflag.SliceValue); ok {
				_ = s.Replace(nil)
			} else {
				_ = f.Value.Set(f.DefValue)
			}
			f.Changed = false
		})
		resetFlags(sub)
	}
}

func TestTrashListRestore(t *testing.T) {
	work := isolateTrash(t)
	path := writeFile(t, filepath.Join(work, "notes.txt"), "keep me")

	out, err := run(t, "", "trash", path)
	require.NoError(t, err)
	assert.Contains(t, out, "recycled "+path)
	assert.NoFileExists(t, path)

	out, err = run(t, "", "list")
	require.NoError(t, err)
	assert.Contains(t, out, path)
	assert.Contains(t, out, "7 B")

	// The path is enough to name the item.
	out, err = run(t, "", "restore", path)
	require.NoError(t, err)
	assert.Contains(t, out, "restored "+path)
	assert.FileExists(t, path)
}

func TestTrashQuiet(t *testing.T) {
	work := isolateTrash(t)
	path := writeFile(t, filepath.Join(work, "quiet.txt"), "x")

	out, err := run(t, "", "trash", "--quiet", path)
	require.NoError(t, err)
	assert.Empty(t, out)
}

func TestTrashReportsMissingPaths(t *testing.T) {
	work := isolateTrash(t)
	_, err := run(t, "", "trash", filepath.Join(work, "absent.txt"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "absent.txt")
}

func TestListJSON(t *testing.T) {
	work := isolateTrash(t)
	path := writeFile(t, filepath.Join(work, "data.bin"), "0123456789")
	_, err := run(t, "", "trash", path)
	require.NoError(t, err)

	out, err := run(t, "", "list", "--json")
	require.NoError(t, err)

	var items []recycler.Item
	require.NoError(t, json.Unmarshal([]byte(out), &items))
	require.Len(t, items, 1)
	assert.Equal(t, path, items[0].OriginalPath)
	assert.Equal(t, int64(10), items[0].Size)
}

func TestListEmpty(t *testing.T) {
	isolateTrash(t)

	out, err := run(t, "", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "empty")

	out, err = run(t, "", "list", "--json")
	require.NoError(t, err)
	assert.Equal(t, "[]", strings.TrimSpace(out))
}

func TestRestoreTo(t *testing.T) {
	work := isolateTrash(t)
	path := writeFile(t, filepath.Join(work, "somewhere.txt"), "hello")
	_, err := run(t, "", "trash", path)
	require.NoError(t, err)

	dest := filepath.Join(work, "new", "place.txt")
	out, err := run(t, "", "restore", "--to", dest, "somewhere.txt")
	require.NoError(t, err)
	assert.Contains(t, out, "restored "+dest)

	content, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
}

func TestRestoreToRefusesSeveralItems(t *testing.T) {
	work := isolateTrash(t)
	first := writeFile(t, filepath.Join(work, "a.txt"), "a")
	second := writeFile(t, filepath.Join(work, "b.txt"), "b")
	_, err := run(t, "", "trash", first, second)
	require.NoError(t, err)

	_, err = run(t, "", "restore", "--to", filepath.Join(work, "out"), "a.txt", "b.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exactly one")
}

func TestAmbiguousReferenceIsRejected(t *testing.T) {
	work := isolateTrash(t)
	first := writeFile(t, filepath.Join(work, "one", "same.txt"), "first")
	second := writeFile(t, filepath.Join(work, "two", "same.txt"), "second")
	_, err := run(t, "", "trash", first, second)
	require.NoError(t, err)

	_, err = run(t, "", "restore", "same.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "matches 2 items")
	assert.NoFileExists(t, first, "nothing should have been restored")
	assert.NoFileExists(t, second, "nothing should have been restored")
}

func TestUnknownReferenceIsRejected(t *testing.T) {
	isolateTrash(t)
	_, err := run(t, "", "restore", "nothing-like-this")
	require.ErrorIs(t, err, recycler.ErrNotFound)
}

// The daemon command has to run against a bin under no pressure and give nothing back: room is the
// normal.
func TestTheDaemonCommandSweepsOnceAndKeepsWhatItCan(t *testing.T) {
	work := isolateTrash(t)
	_, err := run(t, "", "trash", writeFile(t, filepath.Join(work, "kept.txt"), "kept"))
	require.NoError(t, err)

	_, err = run(t, "", "daemon", "--once")
	require.NoError(t, err)

	items, err := recycler.List()
	require.NoError(t, err)
	assert.Len(t, items, 1, "a sweep with room to spare took something anyway")
}

// What a sweep destroyed has to be said out loud, and a failure to destroy something has to be said.
func TestEvictionsAreReported(t *testing.T) {
	var out bytes.Buffer
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	reportEvictions(&out, []recycler.Eviction{
		{Item: recycler.Item{Name: "gone.txt", Size: 4096, DeletedAt: when}},
		{Item: recycler.Item{Name: "kept.txt", OriginalPath: "/home/ada/kept.txt", Size: 1 << 20, DeletedAt: when},
			Reason: "disk pressure"},
		{Item: recycler.Item{Name: "stuck.txt"}, Error: errors.New("permission denied")},
	}, nil)

	got := out.String()
	assert.Contains(t, got, "evicted gone.txt (4.0 KiB")
	assert.Contains(t, got, "evicted /home/ada/kept.txt (1.0 MiB", "the original path names what went")
	assert.Contains(t, got, "): disk pressure\n", "the reason says which rule chose it")
	assert.Contains(t, got, "could not evict stuck.txt: permission denied")
}

func TestASweepFailureIsReported(t *testing.T) {
	var out bytes.Buffer
	reportEvictions(&out, nil, errors.New("no such filesystem"))
	assert.Contains(t, out.String(), "sweep failed: no such filesystem")
}

// TestNoDestructiveCommands locks down what this CLI must never grow: a way to destroy that skips
// the selectors and the agent check of "empty".
func TestNoDestructiveCommands(t *testing.T) {
	for _, name := range []string{"purge", "remove", "destroy", "shred", "wipe"} {
		for _, cmd := range rootCmd.Commands() {
			assert.NotEqual(t, name, cmd.Name(), "the CLI grew a %q command", name)
			assert.NotContains(t, cmd.Aliases, name, "%q is an alias of %q", name, cmd.Name())
		}
	}

	// The names a user reaches for to delete something must keep meaning "recycle it", so typing any.
	for _, cmd := range rootCmd.Commands() {
		for _, alias := range []string{"rm", "delete"} {
			if slices.Contains(cmd.Aliases, alias) {
				assert.Equal(t, "trash", cmd.Name(), "%q no longer recycles", alias)
			}
		}
	}

	work := isolateTrash(t)
	path := writeFile(t, filepath.Join(work, "safe.txt"), "safe")
	_, err := run(t, "", "trash", path)
	require.NoError(t, err)

	_, err = run(t, "y\n", "purge", "--yes", "safe.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown command")

	items, err := recycler.List()
	require.NoError(t, err)
	assert.Len(t, items, 1, "the item must still be in the recycle bin")
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		-1:            "?",
		0:             "0 B",
		999:           "999 B",
		1024:          "1.0 KiB",
		1536:          "1.5 KiB",
		1024 * 1024:   "1.0 MiB",
		3 << 30:       "3.0 GiB",
		5 << 40:       "5.0 TiB",
		1 << 50:       "1.0 PiB",
		1024*1024 - 1: "1024.0 KiB",
	}
	for size, want := range cases {
		assert.Equal(t, want, humanSize(size), "humanSize(%d)", size)
	}
}

func TestPathsEqual(t *testing.T) {
	assert.True(t, pathsEqual("/a/b", "/a/b"))
	assert.True(t, pathsEqual("/a/./b", "/a/b"))
	assert.False(t, pathsEqual("", "/a/b"))
	assert.False(t, pathsEqual("/a/b", ""))
	assert.Equal(t, caseInsensitiveFilesystem, pathsEqual("/a/B", "/a/b"))
}

// A reference is usually the path the user typed, which is relative to wherever they are standing.
func TestAReferenceCanBeAPathRelativeToHere(t *testing.T) {
	rel := filepath.Join("sub", "notes.txt")
	item := recycler.Item{ID: "id-1", Name: "notes.txt", OriginalPath: absOrSelf(rel)}

	got, err := resolve([]recycler.Item{item}, rel)
	require.NoError(t, err)
	assert.Equal(t, "id-1", got.ID)
}

// A full screen needs a terminal to draw on and a terminal to type at.
func TestAFullScreenNeedsATerminalAtBothEnds(t *testing.T) {
	assert.False(t, interactive())

	null, err := os.Open(os.DevNull)
	require.NoError(t, err)
	t.Cleanup(func() { null.Close() })
	assert.True(t, charDevice(null), "the null device is a character device")

	plain, err := os.Open(writeFile(t, filepath.Join(t.TempDir(), "plain"), ""))
	require.NoError(t, err)
	t.Cleanup(func() { plain.Close() })
	assert.False(t, charDevice(plain), "a regular file is not a terminal")
}
