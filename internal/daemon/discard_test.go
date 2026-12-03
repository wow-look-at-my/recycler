package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestADiscardPatternMatchesAPathAndWhatIsUnderIt(t *testing.T) {
	t.Serial("sets HOME")
	t.Setenv("HOME", "/home/ada")
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"node_modules", "/home/ada/app/node_modules", true},
		{"node_modules", "/home/ada/app/node_modules/left-pad/index.js", true},
		{"node_modules", "/home/ada/app/node_modules_old", false},
		{"node_modules", "/home/ada/app", false},

		{"*.pyc", "/srv/app/__pycache__/mod.cpython-312.pyc", true},
		{"*.pyc", "/srv/app/mod.py", false},
		{"build-?", "/srv/build-1/out", true},
		{"build-?", "/srv/build-12/out", false},
		{"cache[0-9]", "/srv/cache7", true},

		{"/srv/*/target", "/srv/app/target/debug/app", true},
		{"/srv/*/target", "/srv/app/sub/target", false},
		{"/srv/**/target", "/srv/app/sub/target", true},
		{"/srv/**/target", "/srv/target", true},
		{"/srv/**/target", "/opt/app/target", false},
		{"/srv/out/**", "/srv/out/a/b", true},

		{"~/src/*/target", "/home/ada/src/app/target", true},
		{"~/src/*/target", "/home/bob/src/app/target", false},
		{"dist/assets", "/srv/site/dist/assets/app.js", true},
		{"dist/assets", "/srv/site/dist/app.js", false},
		{" target/ ", "/srv/app/target", true},
	}
	for _, c := range cases {
		_, got := discarded([]string{c.pattern}, c.path)
		assert.Equal(t, c.want, got, "%q against %s", c.pattern, c.path)
	}

	pattern, ok := discarded([]string{"dist", "target"}, "/srv/app/target/x")
	assert.True(t, ok)
	assert.Equal(t, "target", pattern, "the answer names the pattern that matched")

	_, ok = discarded(nil, "/srv/app/target")
	assert.False(t, ok, "nothing is discarded with no pattern")
}

func TestAPatternTooWideIsRefused(t *testing.T) {
	t.Serial("sets HOME")
	t.Setenv("HOME", "/home/ada")
	for _, pattern := range []string{
		"", "  ", "/", "~", "*", "**", "**/*", "/home", "/home/*", "/home/ada", "/*/ada", "ada", "a*", "~/**",
		"../build", "./build", "/srv/../home", "[", "/srv/[a-",
	} {
		assert.Error(t, ValidateDiscard(pattern), "%q", pattern)
	}
	for _, pattern := range []string{
		"node_modules", "target", "*.o", "~/src/*/target", "~/src/**", "/var/tmp/build-*", "/srv/**/dist", "~/.cache",
	} {
		assert.NoError(t, ValidateDiscard(pattern), "%q", pattern)
	}

	assert.Error(t, Settings{Discard: []string{"target", "*"}}.Validate(), "one bad pattern refuses the settings")
	assert.NoError(t, Settings{Discard: []string{"target"}}.Validate())
}

func TestSettingsAddAndDropADiscardPattern(t *testing.T) {
	s := Settings{}.WithDiscard("target").WithDiscard(" dist ").WithDiscard("target")
	assert.Equal(t, []string{"dist", "target"}, s.Discard, "a pattern is held once")
	assert.Equal(t, []string{"dist"}, s.WithoutDiscard("target").Discard)
	assert.Len(t, s.Discard, 2, "the settings it came from are as they were")
	assert.Contains(t, s.describe(), "keep nothing recycled from dist")
}

// A path under a discard pattern is deleted, and the bin is never asked to take it. Every other path is recycled.
func TestAPathUnderADiscardPatternIsDeletedNotRecycled(t *testing.T) {
	s := newShelf(t)
	s.free[filepath.Dir(s.work)] = [2]uint64{900, 1000}
	build := filepath.Join(s.work, "app", "build")
	require.NoError(t, os.MkdirAll(filepath.Join(build, "obj"), 0o700))
	object := filepath.Join(build, "obj", "main.o")
	require.NoError(t, os.WriteFile(object, []byte("object"), 0o600))
	notes := filepath.Join(s.work, "notes.txt")
	require.NoError(t, os.WriteFile(notes, []byte("notes"), 0o600))
	other := filepath.Join(s.work, "rebuild")
	require.NoError(t, os.WriteFile(other, []byte("not a build folder"), 0o600))

	r := &room{b: s.bin, free: s.probe, same: s.same, discard: []string{"build"}}
	disposals, err := r.recycle([]string{object, notes, other, build})
	require.NoError(t, err)
	require.Len(t, disposals, 4)

	assert.Equal(t, object, disposals[0].Path)
	assert.True(t, disposals[0].Permanent, "a file inside the build folder")
	assert.Equal(t, "the settings keep nothing recycled from build", disposals[0].Reason)
	assert.False(t, disposals[1].Permanent)
	assert.False(t, disposals[2].Permanent, "a name that only holds the pattern is not a match")
	assert.True(t, disposals[3].Permanent, "the build folder itself")

	assert.NoDirExists(t, build)
	assert.Equal(t, []string{notes, other}, s.bin.asked)
	assert.Equal(t, []string{"notes.txt", "rebuild"}, s.bin.names())
	assert.Empty(t, s.bin.evicted, "a discard costs the bin nothing")
}

// A pattern written through a symbolic link matches the path a caller spells without it, and the other way round.
func TestADiscardPatternMatchesThroughASymbolicLink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	real := filepath.Join(root, "real")
	require.NoError(t, os.MkdirAll(filepath.Join(real, "out"), 0o700))
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(real, link))

	_, ok := discarded([]string{filepath.Join(real, "out")}, filepath.Join(link, "out", "a.o"))
	assert.True(t, ok)
	_, ok = discarded([]string{filepath.Join(link, "out")}, filepath.Join(link, "out", "a.o"))
	assert.True(t, ok)
}

// No path is discarded until a person adds a pattern: a recycle with no settings file keeps everything.
func TestNothingIsDiscardedByDefault(t *testing.T) {
	t.Serial("replaces StateDir")
	dir := t.TempDir()
	old := StateDir
	StateDir = func() (string, error) { return filepath.Join(dir, "absent"), nil }
	t.Cleanup(func() { StateDir = old })

	patterns, err := discardPatterns()
	require.NoError(t, err)
	assert.Empty(t, patterns)
	assert.NoDirExists(t, filepath.Join(dir, "absent"), "reading the settings creates nothing")
	assert.Empty(t, Settings{}.Discard)
}

// A settings file that cannot be read discards nothing, and says so: a typing mistake must not delete, and must not
// pass in silence.
func TestASettingsFileThatCannotBeReadDiscardsNothing(t *testing.T) {
	t.Serial("replaces StateDir")
	dir := t.TempDir()
	old := StateDir
	StateDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { StateDir = old })

	require.NoError(t, os.WriteFile(filepath.Join(dir, settingsFile), []byte(`{"discard": ["build"`), 0o600))
	patterns, err := discardPatterns()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no discard pattern was applied")
	assert.Empty(t, patterns)

	require.NoError(t, os.WriteFile(filepath.Join(dir, settingsFile), []byte(`{"discard": ["build", "*.o"]}`), 0o600))
	patterns, err = discardPatterns()
	require.NoError(t, err)
	assert.Equal(t, []string{"build", "*.o"}, patterns)
}

