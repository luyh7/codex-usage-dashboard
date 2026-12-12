//go:build !windows && !darwin

package updates

import (
	"context"
	"os/exec"
)

func install(ctx context.Context, path, _ string) error {
	// Let the system authenticate the user and maintain the package database.
	return exec.CommandContext(ctx, "pkexec", "/usr/bin/dpkg", "--install", path).Run()
}
