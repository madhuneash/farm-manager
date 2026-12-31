//go:build !windows

package shop

import "os/exec"

func hideWindow(*exec.Cmd) {}
