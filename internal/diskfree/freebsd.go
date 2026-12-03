//go:build freebsd

// Free reports the available and total bytes of the filesystem holding path.

package diskfree

import "golang.org/x/sys/unix"

// Free reports the available and total bytes of the filesystem holding path.
// Total counts only blocks this caller can reach; see [reachable]. FreeBSD
// spells the available count signed and the other counts unsigned. The
// available count goes negative once the reserve is eaten into.
func Free(path string) (avail, total uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	block := uint64(st.Bsize)
	if st.Bavail < 0 {
		return 0, st.Blocks * block, nil
	}
	return uint64(st.Bavail) * block, reachable(st.Blocks, st.Bfree, uint64(st.Bavail)) * block, nil
}
