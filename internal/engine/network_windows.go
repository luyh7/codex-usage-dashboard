package engine

import (
	"golang.org/x/sys/windows"
	"path/filepath"
)

func networkMount(path string) (bool, bool) {
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_REMOTE, true
}
