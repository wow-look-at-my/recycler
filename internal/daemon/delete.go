// delete.go holds Delete.

package daemon

import (
	"context"
	"fmt"

	"github.com/wow-look-at-my/recycler/internal/bin"
	"github.com/wow-look-at-my/recycler/internal/trash"
)

// DeleteProgress is how far a [Delete] has got.
type DeleteProgress struct {
	// Index is how many of the IDs are finished, deleted or failed.
	Index int
	// Item is the item that goes now.
	Item bin.Item
	// Freed is the bytes of Item removed so far.
	Freed int64
}

// Delete permanently removes the items a person picked out of the bin by ID.
// It reports each item with what became of it. It tells progress when an item
// starts and when a file of it goes. A nil progress is told nothing. A ctx
// that ends stops the delete before the next item.
func Delete(ctx context.Context, ids []string, progress func(DeleteProgress)) ([]Eviction, error) {
	if err := refuseAgent("delete from the recycle bin"); err != nil {
		return nil, err
	}
	b, err := trash.Backend()
	if err != nil {
		return nil, err
	}
	return deleteFrom(ctx, b, ids, progress)
}

func deleteFrom(ctx context.Context, b bin.Backend, ids []string, progress func(DeleteProgress)) ([]Eviction, error) {
	items, err := b.List()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]bin.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	if progress == nil {
		progress = func(DeleteProgress) {}
	}
	evicted := make([]Eviction, 0, len(ids))
	for i, id := range ids {
		if ctx.Err() != nil {
			break
		}
		it, ok := byID[id]
		if !ok {
			evicted = append(evicted, Eviction{Item: bin.Item{ID: id}, Error: fmt.Errorf("%w: %s", bin.ErrNotFound, id)})
			continue
		}
		at := DeleteProgress{Index: i, Item: it}
		progress(at)
		ev := Eviction{Item: it, Reason: "deleted by hand"}
		if err := b.Evict(id, func(n int64) {
			at.Freed += n
			progress(at)
		}); err != nil {
			ev.Error = fmt.Errorf("evicting %s: %w", id, err)
		}
		evicted = append(evicted, ev)
	}
	return evicted, nil
}
