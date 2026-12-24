//go:build !windows

package cmdutil

import "os/exec"

// HideWindow is a no-op on Unix systems.
func HideWindow(cmd *exec.Cmd) {}
