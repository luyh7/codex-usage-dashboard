package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func install(ctx context.Context, archive, v string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") || filepath.Dir(exe) != filepath.Join(app, "Contents", "MacOS") {
		return errors.New("open the installed .app to update")
	}
	return replaceBundle(ctx, archive, app, v, func(path string) error {
		return exec.Command("/usr/bin/open", "-n", path).Run()
	})
}

func replaceBundle(ctx context.Context, archive, app, v string, start func(string) error) error {
	// The archive has already been authenticated. Stage it on the same volume.
	dir, err := os.MkdirTemp(filepath.Dir(app), ".cud-stage-")
	if err != nil {
		return err
	}
	defer func() {
		if dir != "" {
			os.RemoveAll(dir)
		}
	}()
	if err = exec.CommandContext(ctx, "/usr/bin/tar", "-xzf", archive, "-C", dir).Run(); err != nil {
		return err
	}
	next := filepath.Join(dir, "Codex Usage Dashboard MyGo.app")
	if err = exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", next).Run(); err != nil {
		return err
	}
	data, err := exec.CommandContext(ctx, filepath.Join(next, "Contents/MacOS/codex-usage-dashboard"), "--build-info").Output()
	var build struct{ Version, UI string }
	if err != nil || json.Unmarshal(data, &build) != nil || build.Version != v || build.UI != "mygo" {
		return errors.New("invalid application bundle")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = unix.RenamexNp(app, next, unix.RENAME_SWAP); err != nil {
		return err
	}
	if err = start(app); err != nil {
		if rollback := unix.RenamexNp(app, next, unix.RENAME_SWAP); rollback != nil {
			dir = ""
			return fmt.Errorf("restart failed, previous bundle retained at %s: %w", next, rollback)
		}
		return err
	}
	return nil
}
