package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wow-look-at-my/recycler"
	"github.com/wow-look-at-my/tml"
)

// holdDelete makes the delete wait at its start until the test lets it go. It answers what lets it go.
func holdDelete(t *testing.T) (release func()) {
	t.Helper()
	real := deleteEach
	gate := make(chan struct{})
	deleteEach = func(ctx context.Context, ids []string, progress func(recycler.DeleteProgress)) ([]recycler.Eviction, error) {
		<-gate
		return real(ctx, ids, progress)
	}
	t.Cleanup(func() { deleteEach = real })
	return func() { close(gate) }
}

// startDelete marks every item, asks to delete them and says yes. It answers where the delete sends its messages.
func startDelete(t *testing.T, m *model, p *tml.Program) chan tml.Msg {
	t.Helper()
	inbox := make(chan tml.Msg, 16)
	m.post = func(msg tml.Msg) { inbox <- msg }
	for _, key := range []string{"a", "d", "y"} {
		tap(t, m, p, key)
	}
	require.NotNil(t, m.deleting, "the delete is in progress")
	return inbox
}

// finish takes the messages of a delete until it is over.
func finish(m *model, p *tml.Program, inbox chan tml.Msg) {
	for m.deleting != nil {
		m.Update(p, <-inbox)
	}
}

func TestADeleteShowsHowFarItHasGot(t *testing.T) {
	noAgent(t)
	m, _ := binWith(t, "a.txt", "b.txt")
	release := holdDelete(t)
	p := program(t, m)
	inbox := startDelete(t, m, p)
	targets := m.deleting.targets
	require.Len(t, targets, 2)

	out := screen(t, m)
	assert.Contains(t, out, "Deleting permanently")
	assert.Contains(t, out, "1 of 2: "+targets[0].Name)
	assert.Contains(t, out, "  0%")
	assert.Contains(t, out, "esc stops after this item")

	// Both files are the same length, so the first one is half of the bar.
	m.Update(p, deleteStep{Index: 1, Item: targets[1]})
	out = screen(t, m)
	assert.Contains(t, out, "2 of 2: "+targets[1].Name)
	assert.Contains(t, out, " 50%")
	assert.Contains(t, out, humanSize(targets[0].Size)+" of "+humanSize(targets[0].Size+targets[1].Size))

	m.Update(p, deleteStep{Index: 1, Item: targets[1], Freed: targets[1].Size})
	assert.Contains(t, screen(t, m), "100%")

	release()
	finish(m, p, inbox)
	assert.NotContains(t, screen(t, m), "Deleting permanently")
	assert.Equal(t, "deleted 2 items permanently", m.status)
	assert.Empty(t, m.shown)
}

// A file can be longer than the size its item recorded. The bar still never runs past the item.
func TestTheBarNeverRunsPastAnItem(t *testing.T) {
	d := &deletion{
		targets: []recycler.Item{{Size: 100}, {Size: recycler.SizeUnknown}, {Size: 300}},
		before:  []int64{0, 100, 101, 401},
	}
	d.at = recycler.DeleteProgress{Index: 0, Freed: 5000}
	done, total := d.deleted()
	assert.Equal(t, int64(100), done)
	assert.Equal(t, int64(401), total)

	d.at = recycler.DeleteProgress{Index: 2, Freed: 150}
	done, _ = d.deleted()
	assert.Equal(t, int64(251), done)

	d.at = recycler.DeleteProgress{Index: 3}
	done, _ = d.deleted()
	assert.Equal(t, total, done, "the delete is over")
}

func TestNoKeyActsBehindTheProgressBar(t *testing.T) {
	noAgent(t)
	m, _ := binWith(t, "a.txt", "b.txt")
	release := holdDelete(t)
	p := program(t, m)
	inbox := startDelete(t, m, p)

	for _, key := range []string{"q", "enter", "space", "d", "y", "r", "v", "/", "down"} {
		tap(t, m, p, key)
	}
	assert.False(t, m.quitting, "q waits for the delete")
	assert.Equal(t, askNone, m.ask)
	assert.False(t, m.filtering)
	assert.False(t, m.deleting.stopping)

	release()
	finish(m, p, inbox)
	assert.Empty(t, m.shown)
}

func TestEscStopsADeleteBeforeTheNextItem(t *testing.T) {
	noAgent(t)
	m, _ := binWith(t, "a.txt", "b.txt")
	release := holdDelete(t)
	p := program(t, m)
	inbox := startDelete(t, m, p)

	tap(t, m, p, "esc")
	assert.Contains(t, screen(t, m), "stops after this item")
	assert.False(t, m.quitting, "esc stops the delete, not the program")

	release()
	finish(m, p, inbox)
	assert.Equal(t, "stopped with 2 still in the bin", m.status)
	assert.Len(t, m.shown, 2)
	items, err := recycler.List()
	require.NoError(t, err)
	assert.Len(t, items, 2)
}

// Ctrl+c leaves only once the delete has stopped, so no item is left half deleted.
func TestCtrlCWaitsForTheDeleteToStop(t *testing.T) {
	noAgent(t)
	m, _ := binWith(t, "a.txt")
	release := holdDelete(t)
	p := program(t, m)
	inbox := startDelete(t, m, p)

	tap(t, m, p, "ctrl+c")
	assert.False(t, m.quitting, "the delete is still on its item")

	release()
	finish(m, p, inbox)
	assert.True(t, m.quitting)
}

// A pointer event is routed to the view first, and what the view makes of it must not act behind the bar.
func TestNoEventActsBehindTheProgressBar(t *testing.T) {
	noAgent(t)
	m, _ := binWith(t, "a.txt", "b.txt")
	release := holdDelete(t)
	p := program(t, m)
	inbox := startDelete(t, m, p)

	m.Update(p, tml.Event{Kind: tml.Activated, Action: "cancel"})
	m.Update(p, tml.Event{Kind: tml.Activated, ID: "rows", Part: "header:0"})
	assert.Equal(t, sortDeleted, m.sortBy)
	assert.NotNil(t, m.deleting)

	release()
	finish(m, p, inbox)
	assert.Empty(t, m.shown)
}
