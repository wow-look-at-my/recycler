package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wow-look-at-my/recycler"
)

func TestNoPathIsDiscardedByDefault(t *testing.T) {
	noAgent(t)
	work := isolateTrash(t)
	isolateState(t)

	out, err := run(t, "", "config")
	require.NoError(t, err)
	assert.Contains(t, out, "discard: none")

	build := filepath.Join(work, "build")
	writeFile(t, filepath.Join(build, "main.o"), "object")
	out, err = run(t, "", "trash", build)
	require.NoError(t, err)
	assert.Contains(t, out, "recycled "+build)
	assert.Equal(t, []string{"build"}, listedNames(t))
}

func TestARecycleFromADiscardPatternDeletes(t *testing.T) {
	noAgent(t)
	work := isolateTrash(t)
	isolateState(t)

	out, err := run(t, "", "config", "discard", "add", "build")
	require.NoError(t, err)
	assert.Contains(t, out, "a recycle from build now deletes permanently")
	_, err = run(t, "", "config", "discard", "add", filepath.Join(work, "*", "target"))
	require.NoError(t, err)

	out, err = run(t, "", "config")
	require.NoError(t, err)
	assert.Contains(t, out, "discard: build\n")
	assert.Contains(t, out, "discard: "+filepath.Join(work, "*", "target")+"\n")

	build := filepath.Join(work, "app", "build")
	object := writeFile(t, filepath.Join(build, "obj", "main.o"), "object")
	target := filepath.Join(work, "app", "target")
	writeFile(t, filepath.Join(target, "debug", "app"), "binary")
	notes := writeFile(t, filepath.Join(work, "app", "notes.txt"), "notes")

	// --quiet hides what was recycled, and never what.
	out, err = run(t, "", "trash", "--quiet", object, notes, target, build)
	require.NoError(t, err)
	assert.Contains(t, out, "deleted "+object+" permanently, not recycled: the settings keep nothing recycled from build")
	assert.Contains(t, out, "deleted "+target+" permanently, not recycled")
	assert.Contains(t, out, "deleted "+build+" permanently, not recycled")
	assert.NotContains(t, out, "notes.txt")

	assert.NoDirExists(t, build)
	assert.NoDirExists(t, target)
	assert.Equal(t, []string{"notes.txt"}, listedNames(t), "only what no pattern matches reached the bin")

	out, err = run(t, "", "config", "discard", "remove", "build")
	require.NoError(t, err)
	assert.Contains(t, out, "a recycle from build goes to the bin again")
	_, err = run(t, "", "config", "discard", "remove", "build")
	require.Error(t, err, "it is not a pattern any more")

	writeFile(t, filepath.Join(build, "main.o"), "object")
	_, err = run(t, "", "trash", build)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"notes.txt", "build"}, listedNames(t))
}

// A pattern that takes in the home directory would turn nearly every recycle into a delete.
func TestADiscardPatternTooWideIsRefused(t *testing.T) {
	noAgent(t)
	isolateTrash(t)
	isolateState(t)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	for _, pattern := range []string{"*", "**", "/", "~", home, filepath.Dir(home), filepath.Join(filepath.Dir(home), "*"), "../x", "["} {
		_, err := run(t, "", "config", "discard", "add", pattern)
		assert.Error(t, err, "%q", pattern)
	}
	s, err := recycler.LoadDaemonSettings()
	require.NoError(t, err)
	assert.Empty(t, s.Discard)
}

func TestAnAgentSessionCannotAddADiscardPattern(t *testing.T) {
	noAgent(t)
	work := isolateTrash(t)
	isolateState(t)
	_, err := run(t, "", "config", "discard", "add", "target")
	require.NoError(t, err)

	t.Setenv("CLAUDECODE", "1")
	_, err = run(t, "", "config", "discard", "add", "build")
	require.ErrorIs(t, err, recycler.ErrAgentSession)
	_, err = run(t, "", "config", "discard", "remove", "target")
	require.ErrorIs(t, err, recycler.ErrAgentSession)

	s, err := recycler.LoadDaemonSettings()
	require.NoError(t, err)
	assert.Equal(t, []string{"target"}, s.Discard)

	// The pattern a person added still holds for a recycle the agent makes.
	target := filepath.Join(work, "target")
	writeFile(t, filepath.Join(target, "out"), "output")
	out, err := run(t, "", "trash", target)
	require.NoError(t, err)
	assert.Contains(t, out, "deleted "+target+" permanently")
}

// A settings file with a mistake in it discards nothing. The path reaches the bin, and the command fails and says why.
func TestASettingsFileWithAMistakeDeletesNothing(t *testing.T) {
	noAgent(t)
	work := isolateTrash(t)
	state := isolateState(t)
	require.NoError(t, os.WriteFile(filepath.Join(state, "settings.json"), []byte(`{"discard": ["build"`), 0o600))

	build := filepath.Join(work, "build")
	writeFile(t, filepath.Join(build, "main.o"), "object")
	out, err := run(t, "", "trash", build)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no discard pattern was applied")
	assert.Contains(t, out, "recycled "+build)
	assert.Equal(t, []string{"build"}, listedNames(t))
}
