//go:build !darwin && !windows && !linux

package engine

func networkMount(string) (bool, bool) { return false, true }
