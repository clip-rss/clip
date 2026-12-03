//go:build windows

package nativeupdate

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func hideHelper(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func parentExited(pid int) (bool, error) {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 0)
	return status == windows.WAIT_OBJECT_0, err
}

func launchApplication(path string, args []string) error {
	cmd := exec.Command(path, args...)
	hideHelper(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
