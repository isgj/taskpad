package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"taskpad/internal/domain"
)

func (r *Runner) execute(
	state *runState,
	activeKey string,
	baseContext context.Context,
	cancel context.CancelCauseFunc,
	sudoPassword []byte,
) {
	defer clear(sudoPassword)
	defer clear(state.executionEnvironment)

	executionContext := context.Context(baseContext)
	stopTimeout := func() {}
	if state.run.Task.TimeoutSeconds > 0 {
		var timeoutCancel context.CancelFunc
		executionContext, timeoutCancel = context.WithTimeoutCause(
			baseContext,
			time.Duration(state.run.Task.TimeoutSeconds)*time.Second,
			errTimedOut,
		)
		stopTimeout = timeoutCancel
	}
	defer stopTimeout()
	defer cancel(nil)

	command, passwordInput, err := r.command(state.run.Task)
	if err != nil {
		r.finish(state, activeKey, domain.RunFailed, nil, err)
		return
	}
	configureProcess(command)
	if state.run.Task.WorkingDirectory != "" {
		command.Dir = state.run.Task.WorkingDirectory
	}
	command.Env = mergedEnvironment(state.executionEnvironment)

	command.Stdout = runLogWriter{state: state, stream: "stdout", maxBytes: r.config.MaxLogBytes}
	command.Stderr = runLogWriter{state: state, stream: "stderr", maxBytes: r.config.MaxLogBytes}
	if err := command.Start(); err != nil {
		closePasswordInput(passwordInput)
		if state.run.Task.WorkingDirectory != "" {
			err = fmt.Errorf("start task in working directory %q: %w", state.run.Task.WorkingDirectory, err)
		} else {
			err = fmt.Errorf("start task: %w", err)
		}
		r.finish(state, activeKey, domain.RunFailed, nil, err)
		return
	}
	if passwordInput != nil {
		writePassword(passwordInput, sudoPassword)
	}

	pid := command.Process.Pid
	state.mu.Lock()
	state.run.PID = &pid
	state.appendEventLocked("status", state.run)
	state.mu.Unlock()

	waited := make(chan error, 1)
	go func() {
		waited <- command.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waited:
	case <-executionContext.Done():
		stopTermination := terminateProcessTree(command.Process.Pid, r.config.TerminationGrace)
		waitErr = <-waited
		stopTermination()
	}
	if state.run.Task.RequiresSudo {
		r.invalidateSudoTimestamp()
	}

	cause := context.Cause(executionContext)
	status := domain.RunFailed
	switch {
	case errors.Is(cause, errTimedOut):
		status = domain.RunTimedOut
	case errors.Is(cause, errCanceled):
		status = domain.RunCanceled
	case waitErr == nil:
		status = domain.RunSucceeded
	}
	var exitCode *int
	if command.ProcessState != nil {
		code := command.ProcessState.ExitCode()
		exitCode = &code
	}
	r.finish(state, activeKey, status, exitCode, waitErr)
}

func (r *Runner) command(task domain.TaskSnapshot) (*exec.Cmd, io.WriteCloser, error) {
	if !task.RequiresSudo {
		return exec.Command("bash", "-lc", task.Command), nil, nil
	}

	arguments := []string{"-S", "-k", "-p", ""}
	if len(task.Environment) > 0 {
		names := slices.Sorted(maps.Keys(task.Environment))
		arguments = append(arguments, "--preserve-env="+strings.Join(names, ","))
	}
	arguments = append(
		arguments,
		"--",
		"/bin/sh",
		"-c",
		"exec </dev/null\nexec \"$@\"",
		"taskpad-sudo",
		"bash",
		"-lc",
		task.Command,
	)
	command := exec.Command(r.config.SudoExecutable, arguments...)
	passwordInput, err := command.StdinPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("open sudo password input: %w", err)
	}
	return command, passwordInput, nil
}

func (r *Runner) invalidateSudoTimestamp() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, r.config.SudoExecutable, "-k").Run()
}

func invalidSudoPassword(password []byte) bool {
	return len(password) > 4096 ||
		slices.Contains(password, 0) ||
		slices.Contains(password, '\n') ||
		slices.Contains(password, '\r')
}

func writePassword(writer io.WriteCloser, password []byte) {
	payload := make([]byte, len(password)+1)
	copy(payload, password)
	payload[len(password)] = '\n'
	_, _ = writer.Write(payload)
	clear(payload)
	_ = writer.Close()
	clear(password)
}

func closePasswordInput(writer io.WriteCloser) {
	if writer != nil {
		_ = writer.Close()
	}
}

func mergedEnvironment(overrides map[string]string) []string {
	values := make(map[string]string)
	for _, entry := range os.Environ() {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			values[name] = value
		}
	}
	maps.Copy(values, overrides)
	names := slices.Sorted(maps.Keys(values))
	environment := make([]string, 0, len(names))
	for _, name := range names {
		environment = append(environment, name+"="+values[name])
	}
	return environment
}
