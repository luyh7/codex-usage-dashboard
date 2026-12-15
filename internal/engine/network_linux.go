package engine

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func networkMount(path string) (bool, bool) {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return false, false
	}
	switch uint32(st.Type) {
	case unix.CIFS_SUPER_MAGIC, unix.SMB2_SUPER_MAGIC, unix.SMB_SUPER_MAGIC, unix.NFS_SUPER_MAGIC, unix.V9FS_MAGIC, unix.AFS_SUPER_MAGIC, unix.CODA_SUPER_MAGIC, unix.CEPH_SUPER_MAGIC, unix.NCP_SUPER_MAGIC:
		return true, true
	case unix.FUSE_SUPER_MAGIC:
		// Only the mount table distinguishes SSHFS and rclone from local FUSE.
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false, false
		}
		mounts, _ := os.ReadFile("/proc/self/mounts")
		return networkFilesystem(mountType(resolved, string(mounts))), true
	}
	return false, true
}

func mountType(path, mounts string) string {
	longest, kind := 0, ""
	for line := range strings.Lines(mounts) {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		target := strings.ReplaceAll(fields[1], `\040`, " ")
		if len(target) > longest && (path == target || strings.HasPrefix(path, strings.TrimSuffix(target, "/")+"/")) {
			longest, kind = len(target), fields[2]
		}
	}
	return kind
}
