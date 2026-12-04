package recycler

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	agent "github.com/wow-look-at-my/is-this-an-agent"

	"github.com/wow-look-at-my/recycler/internal/daemon"
)

// asAPerson runs the test as a person: a delete is refused for an AI agent session.
func asAPerson(t *testing.T) {
	t.Helper()
	detect := daemon.DetectAgent
	daemon.DetectAgent = func() (agent.Agent, bool) { return agent.Agent{}, false }
	t.Cleanup(func() { daemon.DetectAgent = detect })
	for _, name := range daemon.AgentVars() {
		if old, ok := os.LookupEnv(name); ok {
			require.NoError(t, os.Unsetenv(name))
			t.Cleanup(func() { os.Setenv(name, old) })
		}
	}
}

// A directory in the real bin goes file by file, and the bytes reported end at the size the item recorded.
func TestDeleteEachReportsEachFileOfADirectory(t *testing.T) {
	asAPerson(t)
	work := isolateTrash(t)
	dir := filepath.Join(work, "build")
	for name, content := range map[string]string{"a.o": "aaaa", "b.o": "bb", filepath.Join("deep", "c.o"): "c"} {
		writeFile(t, filepath.Join(dir, name), content)
	}
	keep := writeFile(t, filepath.Join(work, "keep.txt"), "keep")
	recycleAll(t, dir, keep)

	var build Item
	for _, it := range mustList(t) {
		if it.Name == "build" {
			build = it
		}
	}
	require.Equal(t, int64(7), build.Size)

	var freed []int64
	evicted, err := DeleteEach(context.Background(), []string{build.ID}, func(p DeleteProgress) {
		assert.Equal(t, 0, p.Index)
		assert.Equal(t, build.ID, p.Item.ID)
		freed = append(freed, p.Freed)
	})
	require.NoError(t, err)
	require.Len(t, evicted, 1)
	require.NoError(t, evicted[0].Error)

	require.Len(t, freed, 4, "one report as the item starts, and one for each file")
	assert.Zero(t, freed[0])
	assert.IsIncreasing(t, freed)
	assert.Equal(t, build.Size, freed[3])

	left := mustList(t)
	require.Len(t, left, 1, "only what was picked went")
	assert.Equal(t, "keep.txt", left[0].Name)

	evicted, err = Delete(left[0].ID)
	require.NoError(t, err)
	require.Len(t, evicted, 1)
	assert.Empty(t, mustList(t))
}
