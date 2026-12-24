//go:build windows

package cmdutil

import (
	"os/exec"
	"syscall"
)

// HideWindow prevents a console window from flashing when a GUI app spawns child processes on Windows.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
