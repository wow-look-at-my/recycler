package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wow-look-at-my/recycler/internal/bin"
)

func TestDeleteTakesOnlyWhatWasPicked(t *testing.T) {
	b := &listing{items: []bin.Item{item("a", 10, 5), item("b", 10, 6)}}
	evicted, err := deleteFrom(context.Background(), b, []string{"/trash/files/b", "/trash/files/nowhere"}, nil)
	require.NoError(t, err)
	require.Len(t, evicted, 2)

	assert.Equal(t, "b", evicted[0].Item.Name)
	require.NoError(t, evicted[0].Error)
	assert.ErrorIs(t, evicted[1].Error, bin.ErrNotFound, "an ID the bin does not hold is reported, not evicted")
	assert.Equal(t, []string{"/trash/files/b"}, b.evicted)
}

// halves is a bin whose items each go as a pair of files, half the item apiece.
type halves struct{ listing }

func (h *halves) Evict(id string, freed func(int64)) error {
	for _, it := range h.items {
		if it.ID == id && freed != nil {
			freed(it.Size / 2)
			freed(it.Size / 2)
		}
	}
	return h.listing.Evict(id, freed)
}

func TestDeleteSaysHowFarItHasGot(t *testing.T) {
	b := &halves{listing{items: []bin.Item{item("a", 10, 5), item("b", 40, 6)}}}
	var seen []DeleteProgress
	_, err := deleteFrom(context.Background(), b, []string{"/trash/files/a", "/trash/files/b"},
		func(p DeleteProgress) { seen = append(seen, p) })
	require.NoError(t, err)

	type step struct {
		index int
		name  string
		freed int64
	}
	got := make([]step, len(seen))
	for i, p := range seen {
		got[i] = step{p.Index, p.Item.Name, p.Freed}
	}
	assert.Equal(t, []step{
		{0, "a", 0}, {0, "a", 5}, {0, "a", 10},
		{1, "b", 0}, {1, "b", 20}, {1, "b", 40},
	}, got)
}

// A delete that is stopped finishes the item it is on. A half deleted item would restore as a half.
func TestAStoppedDeleteLeavesTheRestInTheBin(t *testing.T) {
	b := &halves{listing{items: []bin.Item{item("a", 10, 5), item("b", 40, 6), item("c", 40, 7)}}}
	ctx, stop := context.WithCancel(context.Background())
	evicted, err := deleteFrom(ctx, b, []string{"/trash/files/a", "/trash/files/b", "/trash/files/c"},
		func(p DeleteProgress) {
			if p.Item.Name == "b" {
				stop()
			}
		})
	require.NoError(t, err)
	assert.Len(t, evicted, 2, "the item it was on is finished, and the next is never started")
	assert.Equal(t, []string{"/trash/files/a", "/trash/files/b"}, b.evicted)
}

func TestAnAgentCannotDelete(t *testing.T) {
	t.Serial("replaces DetectAgent and sets an agent variable")
	noAgent(t)
	t.Setenv("CLAUDECODE", "1")
	_, err := Delete(context.Background(), []string{"/trash/files/a"}, nil)
	require.ErrorIs(t, err, bin.ErrAgentSession)
}
