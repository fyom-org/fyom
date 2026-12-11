//go:build !windows

package playback

import (
	"os/exec"
	"syscall"
)

// detach puts the child in its own session so it keeps running (and
// keeps its window) after fyom exits.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
