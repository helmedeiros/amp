package applescript

import (
	"os/exec"
	"syscall"
)

// killWithChildren puts the command in its own process group and, on
// cancellation, kills the whole group so nothing it spawned outlives the call.
func killWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
