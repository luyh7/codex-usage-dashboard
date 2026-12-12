//go:build !windows

package engine

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"time"
)

func machineIdentity() (string, string) {
	prefix, identity := "linux", ""
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		prefix = "mac"
		b, _ := exec.CommandContext(ctx, "ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
		if m := regexp.MustCompile(`"IOPlatformUUID"\s*=\s*"([^"]+)"`).FindSubmatch(b); m != nil {
			identity = string(m[1])
		}
	default:
		b, _ := os.ReadFile("/etc/machine-id")
		identity = string(b)
		if os.Getenv("WSL_DISTRO_NAME") != "" {
			prefix = "wsl"
		}
	}
	return prefix, identity
}
