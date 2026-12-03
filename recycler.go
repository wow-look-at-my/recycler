// ErrDaemonRunning is returned.

package recycler

import (
	"context"
	"fmt"
	"time"

	"github.com/wow-look-at-my/recycler/internal/bin"
	"github.com/wow-look-at-my/recycler/internal/daemon"
	"github.com/wow-look-at-my/recycler/internal/trash"
)

var (
	ErrUnsupported = bin.ErrUnsupported

	ErrNotFound = bin.ErrNotFound

	ErrUnknownOrigin = bin.ErrUnknownOrigin

	ErrExists = bin.ErrExists

	// ErrDaemonRunning is returned.
	ErrDaemonRunning = bin.ErrDaemonRunning
)

const SizeUnknown = bin.SizeUnknown

type Item = bin.Item

// A Disposal records what a single path handed to [Recycle] got.
type Disposal = bin.Disposal

// An Eviction records an item.
type Eviction = daemon.Eviction

// Pressure is a filesystem the daemon left under its target because everything filling it is live.
type Pressure = daemon.Pressure

// DefaultPollInterval is how often the daemon reads.
const DefaultPollInterval = daemon.DefaultPollInterval

// Available reports whether this platform has a recycle.
func Available() bool {
	_, err := trash.Backend()
	return err == nil
}

// Recycle moves each path to the recycle bin and reports what each got.
func Recycle(paths ...string) ([]Disposal, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	return daemon.Recycle(paths)
}

// List returns everything in the recycle bin, newest at the front.
func List() ([]Item, error) {
	b, err := trash.Backend()
	if err != nil {
		return nil, err
	}
	return b.List()
}

// Get returns the item with the given ID, or [ErrNotFound].
func Get(id string) (Item, error) {
	items, err := List()
	if err != nil {
		return Item{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return Item{}, fmt.Errorf("%w: %s", ErrNotFound, id)
}

// Restore moves the item back to the location.
func Restore(id string) (string, error) {
	return RestoreTo(id, "")
}

// RestoreTo moves the item out of the recycle bin to dest and returns the path it was restored to.
func RestoreTo(id, dest string) (string, error) {
	b, err := trash.Backend()
	if err != nil {
		return "", err
	}
	return b.Restore(id, dest)
}

// FreeTarget returns the number of available bytes the daemon keeps.
func FreeTarget(total uint64) uint64 { return daemon.FreeTarget(total) }

// Sweep reclaims space on every filesystem holding a bin, and reports every a single still under its target afterwards.
func Sweep() ([]Eviction, []Pressure, error) { return daemon.Sweep() }

// RunDaemon sweeps every interval until ctx is done.
func RunDaemon(ctx context.Context, interval time.Duration, report func([]Eviction, []Pressure, error)) error {
	return daemon.Run(ctx, interval, false, report)
}

// RunDaemonStandby is [RunDaemon] for a daemon a service manager keeps alive:
// where another daemon of the same build or a newer one is sweeping.
func RunDaemonStandby(ctx context.Context, interval time.Duration, report func([]Eviction, []Pressure, error)) error {
	return daemon.Run(ctx, interval, true, report)
}

// InstallDaemon registers exe's daemon with the platform's service manager.
func InstallDaemon(exe string) (string, error) { return daemon.Install(exe) }

// DaemonLockPath returns the file whose lock names the running.
func DaemonLockPath() (string, error) { return daemon.LockPath() }

// EnsureDaemon starts the disk-pressure daemon if none is already.
func EnsureDaemon(exe string) (bool, error) { return daemon.Ensure(exe) }

// A DaemonIdentity names the build behind a daemon.
type DaemonIdentity = daemon.Identity

// SetDaemonVersion names the build this program's daemon reports when it takes the lock.
func SetDaemonVersion(v string) { daemon.Version = v }

// ErrAgentSession is returned when an AI agent session asks to empty the bin or to change the daemon settings.
var ErrAgentSession = bin.ErrAgentSession

// AgentSession answers the agent variable this process has, if it has one.
func AgentSession() (string, bool) { return daemon.AgentSession() }

// An Amount is a byte count or a percentage of a filesystem.
type Amount = daemon.Amount

// ParseAmount reads "20GB", "5GiB" or "15%".
func ParseAmount(s string) (Amount, error) { return daemon.ParseAmount(s) }

// DaemonSettings are what a person can change about the daemon.
type DaemonSettings = daemon.Settings

// LoadDaemonSettings reads the daemon settings.
func LoadDaemonSettings() (DaemonSettings, error) { return daemon.LoadSettings() }

// SaveDaemonSettings writes the daemon settings, which a running daemon reads on its next tick.
func SaveDaemonSettings(s DaemonSettings) error { return daemon.SaveSettings(s) }

// DaemonSettingsPath answers the file the daemon settings live in.
func DaemonSettingsPath() (string, error) { return daemon.SettingsPath() }

// A DaemonTarget is what the settings mean on one filesystem holding a bin.
type DaemonTarget = daemon.Target

// DaemonTargets answers what s means on every filesystem holding a bin.
func DaemonTargets(s DaemonSettings) ([]DaemonTarget, error) { return daemon.Targets(s) }

// EmptyCriteria select what [Empty] gives back.
type EmptyCriteria = daemon.EmptyCriteria

// An EmptyReport is what [Empty] gave back, or would give back.
type EmptyReport = daemon.EmptyReport

// Empty permanently deletes what c selects from the recycle bin, oldest first.
func Empty(c EmptyCriteria, dryRun bool) (EmptyReport, error) { return daemon.Empty(c, dryRun) }


// Delete permanently removes the items with the given IDs from the recycle bin, and reports what became of each.
func Delete(ids ...string) ([]Eviction, error) {
	return daemon.Delete(context.Background(), ids, nil)
}

// DeleteProgress is how far a [DeleteEach] has got: the item that goes now, and the bytes of it removed so far.
type DeleteProgress = daemon.DeleteProgress

// DeleteEach is [Delete] that tells progress when an item starts and when a file of it goes. A ctx that ends stops
// it before the next item, and the items after that stay in the recycle bin.
func DeleteEach(ctx context.Context, ids []string, progress func(DeleteProgress)) ([]Eviction, error) {
	return daemon.Delete(ctx, ids, progress)
}

// RunningDaemon returns the build of the daemon holding the lock, and whether one recorded a build at all.
func RunningDaemon() (DaemonIdentity, bool) { return daemon.Running() }
