package engine

import (
	"path/filepath"
	"strings"
)

func uncShare(path string) bool {
	p := strings.ReplaceAll(path, `\`, "/")
	if !strings.HasPrefix(p, "//") {
		return false
	}
	p = p[2:]
	if len(p) >= 6 && strings.EqualFold(p[:6], "?/UNC/") {
		p = p[6:]
	}
	server, rest, _ := strings.Cut(p, "/")
	share, _, _ := strings.Cut(rest, "/")
	return server != "" && server != "." && server != "?" && share != ""
}

// A new Codex directory may not exist yet. Check its nearest mounted parent.
func networkPath(path string) bool {
	if uncShare(path) {
		return true
	}
	for {
		if remote, ok := networkMount(path); ok {
			return remote
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func networkFilesystem(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case "smbfs", "smb", "smb2", "smb3", "cifs", "nfs", "nfs4", "afpfs", "webdav", "davfs", "ncpfs", "9p", "drvfs", "afs", "coda", "ceph", "glusterfs", "lustre", "sshfs":
		return true
	}
	for _, prefix := range []string{"fuse.sshfs", "fuse.rclone", "fuse.s3fs", "fuse.davfs", "fuse.glusterfs", "fuse.ceph"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
