//go:build windows

package runner

import (
	"io"
	"os/exec"
	"strconv"
	"time"
)

func configureProcess(_ *exec.Cmd) {}

func terminateProcessTree(pid int, grace time.Duration) func() {
	terminateWindowsProcessTree(pid, false)
	timer := time.AfterFunc(grace, func() {
		terminateWindowsProcessTree(pid, true)
	})
	return func() { timer.Stop() }
}

func terminateWindowsProcessTree(pid int, force bool) {
	arguments := []string{"/PID", strconv.Itoa(pid), "/T"}
	if force {
		arguments = append(arguments, "/F")
	}
	command := exec.Command("taskkill", arguments...)
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	_ = command.Run()
}
