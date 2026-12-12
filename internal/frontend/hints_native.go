//go:build !js

package frontend

// On desktop MyGo exposes the tooltip through its accessibility tree.
func describeHint(func() string) {}
