package updates

import (
	"context"
	"os/exec"
)

func install(_ context.Context, path, _ string) error {
	// Start before quitting. NSIS waits for the old executable to be unlocked.
	// The installer owns the temporary download after a successful launch.
	cmd := exec.Command(path, "/UPDATE", "/R")
	return cmd.Start()
}
