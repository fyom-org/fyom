//go:build windows

package playback

import (
	"os/exec"
	"syscall"
)

// detach starts the player in a new detached process group so it
// keeps running after fyom exits.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	const createNewProcessGroup = 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcessGroup}
}
