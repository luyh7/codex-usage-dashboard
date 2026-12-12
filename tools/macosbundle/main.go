// Wrap the local build for Finder. This bundle has an ad hoc
// signature and a separate identifier from the 1.x desktop client.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/luyh7/codex-usage-dashboard/internal/model"
)

const info = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>io.github.luyh7.cud.mygo</string>
<key>CFBundleName</key><string>Codex Usage Dashboard MyGo</string>
<key>CFBundleExecutable</key><string>codex-usage-dashboard</string>
<key>CFBundleIconFile</key><string>icon.icns</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>VERSION</string>
<key>CFBundleVersion</key><string>1</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
`

func bundle(dst string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("macOS codesign required")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), ".mygo-*.app")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	contents := filepath.Join(tmp, "Contents")
	for source, target := range map[string]string{"dist/codex-usage-dashboard": "MacOS/codex-usage-dashboard", "assets/icons/icon.icns": "Resources/icon.icns"} {
		path := filepath.Join(contents, target)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, data, 0755); err != nil {
			return err
		}
	}
	// Tauri restarts the original path after it replaces the bundle.
	if err := os.Symlink("codex-usage-dashboard", filepath.Join(contents, "MacOS", "cousash-desktop")); err != nil {
		return err
	}
	version, _, _ := strings.Cut(model.DashboardVersion, "-")
	plist := strings.Replace(info, "VERSION", version, 1)
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0644); err != nil {
		return err
	}
	cmd := exec.Command("codesign", "--force", "--sign", "-", tmp)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
func main() {
	out := flag.String("o", "dist/Codex Usage Dashboard MyGo.app", "new app bundle path")
	flag.Parse()
	if err := bundle(*out); err != nil {
		log.Fatal(err)
	}
	fmt.Println(*out)
}
