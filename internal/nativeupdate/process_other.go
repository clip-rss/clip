//go:build !windows

package nativeupdate

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"
)

func hideHelper(*exec.Cmd) {}
func parentExited(pid int) (bool, error) {
	err := syscall.Kill(pid, 0)
	if errors.Is(err, syscall.ESRCH) {
		return true, nil
	}
	return false, err
}
func launchApplication(path string, args []string) error {
	cmd := exec.Command(path, args...)
	if strings.HasSuffix(path, ".app") {
		cmd = exec.Command("open", append([]string{"-n", path, "--args"}, args...)...)
		return cmd.Run()
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
