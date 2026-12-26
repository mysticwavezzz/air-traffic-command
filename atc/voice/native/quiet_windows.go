//go:build cgo

package native

import (
	"os/exec"
	"syscall"
)

// quiet keeps Windows from opening a console window for the program.
func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
