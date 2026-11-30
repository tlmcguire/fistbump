//go:build windows

package ai

import (
	"os/exec"
	"syscall"
)

// hideConsole stops Windows from opening a console window for a child process.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
