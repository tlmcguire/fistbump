//go:build !windows

package ai

import "os/exec"

func hideConsole(*exec.Cmd) {}
