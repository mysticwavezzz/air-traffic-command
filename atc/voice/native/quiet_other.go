//go:build cgo && !windows

package native

import "os/exec"

func quiet(*exec.Cmd) {}
