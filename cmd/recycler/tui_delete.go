// tui_delete.go holds the permanent delete, which runs behind a progress bar.

package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/wow-look-at-my/recycler"
	"github.com/wow-look-at-my/tml"
)

// deleteEach is what deletes. A test puts a delete it can hold still in its place.
var deleteEach = recycler.DeleteEach

// progressInterval is the shortest gap between a pair of progress messages.
const progressInterval = 50 * time.Millisecond

// barScale is the full length of the bar. The view takes a whole number.
const barScale = 1000

// A deletion is a delete in progress.
type deletion struct {
	targets []recycler.Item
	// before holds, for each target, the weight of the targets ahead of it. Its last entry is the weight of them all.
	before []int64
	at     recycler.DeleteProgress
	stop   context.CancelFunc
	// stopping says. quit says.
	stopping, quit bool
}

// deleteStep says how far the delete has got, and deleteDone says what became of each item.
type (
	deleteStep recycler.DeleteProgress
	deleteDone struct {
		evicted []recycler.Eviction
		err     error
	}
)

// weight is what an item counts for on the bar. An item of no size, or of unknown size, counts for one byte, so the
// bar moves for it too.
func weight(item recycler.Item) int64 {
	return max(item.Size, 1)
}

// delete starts to remove each target permanently. The work runs off the loop, and its messages move the bar.
func (m *model) delete() {
	targets := m.targets()
	if len(targets) == 0 || m.deleting != nil {
		return
	}
	ids := make([]string, len(targets))
	before := make([]int64, len(targets)+1)
	for i, item := range targets {
		ids[i] = item.ID
		before[i+1] = before[i] + weight(item)
	}
	ctx, stop := context.WithCancel(context.Background())
	m.deleting = &deletion{targets: targets, before: before, at: recycler.DeleteProgress{Item: targets[0]}, stop: stop}

	post := m.post
	go func() {
		var last time.Time
		evicted, err := deleteEach(ctx, ids, func(at recycler.DeleteProgress) {
			if now := time.Now(); now.Sub(last) >= progressInterval {
				last = now
				post(deleteStep(at))
			}
		})
		post(deleteDone{evicted, err})
	}()
}

// deleteKey takes every key while a delete runs. Esc stops the delete after the item it is on, and ctrl+c leaves
// then too. No other key acts behind the bar.
func (m *model) deleteKey(key string) {
	d := m.deleting
	switch key {
	case "ctrl+c":
		d.quit = true
	case "esc":
	default:
		return
	}
	d.stopping = true
	d.stop()
}

// finishDelete reports what the delete did and lists the bin again.
func (m *model) finishDelete(msg deleteDone) {
	d := m.deleting
	if d == nil {
		return
	}
	m.deleting = nil
	d.stop()
	m.quitting = d.quit
	if msg.err != nil {
		m.say(msg.err.Error(), "danger")
		m.reload()
		return
	}
	done, failed := 0, []string{}
	for _, ev := range msg.evicted {
		if ev.Error != nil {
			failed = append(failed, ev.Error.Error())
			continue
		}
		delete(m.marks, ev.Item.ID)
		done++
	}
	if left := len(d.targets) - len(msg.evicted); left > 0 {
		failed = append(failed, fmt.Sprintf("stopped with %d still in the bin", left))
	}
	last := ""
	if done == 1 && len(d.targets) == 1 {
		last = d.targets[0].Name + " permanently"
	}
	m.report("deleted", done, last, failed, 0)
	if done > 1 {
		m.status = strings.Replace(m.status, "items", "items permanently", 1)
	}
	m.reload()
}

// deleted is the weight the delete has removed so far, and the weight of everything it was asked to remove.
func (d *deletion) deleted() (done, total int64) {
	total = d.before[len(d.targets)]
	i := d.at.Index
	if i >= len(d.targets) {
		return total, total
	}
	// A file can be longer than the size its item recorded. The item still counts for no more than its weight.
	return d.before[i] + min(d.at.Freed, weight(d.targets[i])), total
}

// deleteProps is what the progress popup draws from.
func (m *model) deleteProps() (text, size, hint string, bar int) {
	d := m.deleting
	if d == nil {
		return "", "", "", 0
	}
	done, total := d.deleted()
	text = d.at.Item.Name
	if n := len(d.targets); n > 1 {
		text = fmt.Sprintf("%d of %d: %s", min(d.at.Index+1, n), n, text)
	}
	hint = "esc stops after this item"
	if d.stopping {
		hint = "stops after this item"
	}
	return text, humanSize(done) + " of " + humanSize(total), hint, int(done * barScale / total)
}

// deliver takes a message the delete sent. It reports whether the message was one of those.
func (m *model) deliver(msg tml.Msg) bool {
	switch msg := msg.(type) {
	case deleteStep:
		if m.deleting != nil {
			m.deleting.at = recycler.DeleteProgress(msg)
		}
	case deleteDone:
		m.finishDelete(msg)
	default:
		return false
	}
	return true
}
