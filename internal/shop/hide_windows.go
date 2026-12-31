package shop

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a console from flashing up on the desktop.
func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
