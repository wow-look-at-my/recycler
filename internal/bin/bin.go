// ErrUnsupported is returned on platforms with no recycle bin.

package bin

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	// ErrUnsupported is returned on platforms with no recycle bin.
	ErrUnsupported = errors.New("recycler: platform not supported")

	// ErrNotFound is returned when no item in the recycle bin.
	ErrNotFound = errors.New("recycler: item not found in recycle bin")

	// ErrUnknownOrigin is returned by a restore when the item's.
	ErrUnknownOrigin = errors.New("recycler: original location unknown")

	// ErrExists is returned when a restore would overwrite.
	ErrExists = errors.New("recycler: destination already exists")

	// ErrDaemonRunning is returned when another daemon already holds.
	ErrDaemonRunning = errors.New("recycler: a daemon is already running")

	// ErrAgentSession is returned when an AI agent asks to empty the bin or change the daemon settings.
	ErrAgentSession = errors.New("recycler: refused for an AI agent session")
)

const SizeUnknown int64 = -1

type Item struct {
	ID string `json:"id"`

	Name string `json:"name"`

	// OriginalPath is the absolute path the item.
	OriginalPath string `json:"original_path,omitempty"`

	DeletedAt time.Time `json:"deleted_at"`

	Size int64 `json:"size"`

	IsDir bool `json:"is_dir"`
}

// String returns a short human-readable description of the item.
func (i Item) String() string {
	where := i.OriginalPath
	if where == "" {
		where = i.Name + " (original location unknown)"
	}
	return fmt.Sprintf("%s [%s]", where, i.DeletedAt.Format(time.RFC3339))
}

// Sort puts the newest item at the front, with the ID as a tie-breaker so listings are
// stable.
func Sort(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].DeletedAt.Equal(items[j].DeletedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].DeletedAt.After(items[j].DeletedAt)
	})
}

// A Disposal records what a single path handed to Recycle got.
type Disposal struct {
	Path string

	// Permanent marks a path removed outright, with Reason saying why.
	Permanent bool
	Reason    string

	// Evicted is what the bin gave back to make room for the path. Reason says why it had to.
	Evicted []Item
}

// A Backend is the per-platform implementation of the package API.
type Backend interface {
	// Recycle moves each path into the bin and reports every path that went. It never deletes a path.
	Recycle(paths []string) ([]Disposal, error)

	// DirFor answers the bin directory that takes path, an absolute path.
	DirFor(path string) (string, error)
	List() ([]Item, error)
	Restore(id, dest string) (string, error)
	// Evict destroys the item. It tells freed the length of each file as that file goes. A nil freed is told nothing.
	Evict(id string, freed func(int64)) error

	// Dirs answers this user's bin directories, empty ones included.
	Dirs() []string
}

// An Index is a listing that directory watches keep current. Reading it costs
// no file system access.
type Index interface {
	// Refresh applies the changes seen since the last call. It answers the bin directories whose contents changed.
	Refresh() ([]string, error)

	// List answers the items, newest first, as of the last Refresh.
	List() []Item

	// Dirs answers the bin directories, as of the last Refresh.
	Dirs() []string

	Close() error
}

// A Watchable backend can keep an Index.
type Watchable interface {
	Watch() (Index, error)
}
