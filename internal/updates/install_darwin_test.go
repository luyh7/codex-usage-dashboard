package updates

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

func TestPackageSwap(t *testing.T) {
	archive := os.Getenv("CUD_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("run after packaging the Mac client")
	}
	app := filepath.Join(t.TempDir(), "Codex Usage Dashboard.app")
	if err := os.Mkdir(app, 0755); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(app, "previous")
	if err := os.WriteFile(original, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	failed := errors.New("simulated launch failure")
	launch := func(path string) error {
		return exec.Command(filepath.Join(path, "Contents/MacOS/cousash-desktop"), "--build-info").Run()
	}
	if err := replaceBundle(ctx, archive, app, "9.9.9", launch); err == nil {
		t.Fatal("version mismatch")
	}
	if err := replaceBundle(ctx, archive, app, model.DashboardVersion, func(string) error { return failed }); !errors.Is(err, failed) {
		t.Fatal("rollback", err)
	}
	if b, err := os.ReadFile(original); err != nil || string(b) != "preserve" {
		t.Fatal("lost original bundle")
	}
	if err := replaceBundle(ctx, archive, app, model.DashboardVersion, launch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Fatal("old bundle not replaced")
	}
}
