package engine

import "golang.org/x/sys/unix"

func networkMount(path string) (bool, bool) {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return false, false
	}
	return st.Flags&unix.MNT_LOCAL == 0 || networkFilesystem(unix.ByteSliceToString(st.Fstypename[:])), true
}
