package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taskpad/internal/domain"
)

func TestRunnerAllowsDifferentTasksButRejectsDuplicateTask(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096})
	profile := testProfile()
	first := testTask("22222222-2222-4222-8222-222222222222", "First", "sleep 0.2")
	second := testTask("33333333-3333-4333-8333-333333333333", "Second", "sleep 0.2")
	firstRun, err := runs.Start(profile, first, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runs.Start(profile, first, StartOptions{}); !errors.Is(err, ErrTaskRunning) {
		t.Fatalf("duplicate Start() error = %v, want ErrTaskRunning", err)
	}
	secondRun, err := runs.Start(profile, second, StartOptions{})
	if err != nil {
		t.Fatalf("different task did not start in parallel: %v", err)
	}
	waitForStatus(t, runs, firstRun.ID, domain.RunSucceeded)
	waitForStatus(t, runs, secondRun.ID, domain.RunSucceeded)
}

func TestRunnerCapturesOutputAndCancellation(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096, TerminationGrace: 50 * time.Millisecond})
	profile := testProfile()
	task := testTask(
		"44444444-4444-4444-8444-444444444444",
		"Output",
		"printf 'out\\n'; printf 'err\\n' >&2; sleep 5",
	)
	run, err := runs.Start(profile, task, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitForPID(t, runs, run.ID)
	waitForOutput(t, runs, run.ID, "out\n", "err\n")
	if err := runs.Cancel(run.ID); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunCanceled)

	subscription, err := runs.Subscribe(run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()
	var output strings.Builder
	for _, event := range subscription.Events {
		if event.Type != "log" {
			continue
		}
		var entry domain.LogEntry
		if err := json.Unmarshal(event.Data, &entry); err != nil {
			t.Fatal(err)
		}
		output.WriteString(entry.Text)
	}
	if text := output.String(); !strings.Contains(text, "out") || !strings.Contains(text, "err") {
		t.Fatalf("captured output = %q, want stdout and stderr", text)
	}
}

func TestShutdownCancelsActiveRunsAndRejectsNewStarts(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096, TerminationGrace: 50 * time.Millisecond})
	profile := testProfile()
	first := testTask("55555555-5555-4555-8555-555555555555", "First", "sleep 30")
	second := testTask("66666666-6666-4666-8666-666666666666", "Second", "sleep 30")

	firstRun, err := runs.Start(profile, first, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	secondRun, err := runs.Start(profile, second, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitForPID(t, runs, firstRun.ID)
	waitForPID(t, runs, secondRun.ID)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := runs.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, firstRun.ID, domain.RunCanceled)
	waitForStatus(t, runs, secondRun.ID, domain.RunCanceled)

	third := testTask("77777777-7777-4777-8777-777777777777", "Third", "true")
	if _, err := runs.Start(profile, third, StartOptions{}); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("Start() after Shutdown() error = %v, want ErrShuttingDown", err)
	}
}

func TestRunnerReportsWorkingDirectoryStartFailure(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096})
	task := testTask(
		"77777777-7777-4777-8777-777777777777",
		"Missing working directory",
		"printf 'should not run\n'",
	)
	task.WorkingDirectory = filepath.Join(t.TempDir(), "missing")

	run, err := runs.Start(testProfile(), task, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunFailed)

	completed, err := runs.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.PID != nil {
		t.Fatalf("failed run PID = %d, want nil", *completed.PID)
	}

	subscription, err := runs.Subscribe(run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()
	var output strings.Builder
	for _, event := range subscription.Events {
		if event.Type != "log" {
			continue
		}
		var entry domain.LogEntry
		if err := json.Unmarshal(event.Data, &entry); err != nil {
			t.Fatal(err)
		}
		output.WriteString(entry.Text)
	}
	if text := output.String(); !strings.Contains(text, task.WorkingDirectory) {
		t.Fatalf("captured output = %q, want working directory error", text)
	}
}

func waitForPID(t *testing.T, runs *Runner, id string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		run, err := runs.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if run.PID != nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("run did not start a process")
}

func waitForOutput(t *testing.T, runs *Runner, id string, expected ...string) {
	t.Helper()
	subscription, err := runs.Subscribe(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()

	var output strings.Builder
	appendLog := func(event domain.Event) {
		if event.Type != "log" {
			return
		}
		var entry domain.LogEntry
		if err := json.Unmarshal(event.Data, &entry); err != nil {
			t.Fatal(err)
		}
		output.WriteString(entry.Text)
	}
	containsExpected := func() bool {
		for _, text := range expected {
			if !strings.Contains(output.String(), text) {
				return false
			}
		}
		return true
	}
	for _, event := range subscription.Events {
		appendLog(event)
	}
	if containsExpected() {
		return
	}

	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case event, open := <-subscription.Updates:
			if !open {
				t.Fatalf("run output = %q, want %q", output.String(), expected)
			}
			appendLog(event)
			if containsExpected() {
				return
			}
		case <-timer.C:
			t.Fatalf("run output = %q, want %q", output.String(), expected)
		}
	}
}

func TestRunnerTimesOut(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096, TerminationGrace: 50 * time.Millisecond})
	task := testTask("55555555-5555-4555-8555-555555555555", "Timeout", "sleep 5")
	task.TimeoutSeconds = 1
	run, err := runs.Start(testProfile(), task, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunTimedOut)
}

func TestRunnerReportsTruncatedReplay(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 16})
	task := testTask(
		"66666666-6666-4666-8666-666666666666",
		"Truncate",
		"printf 'this output is larger than the retained limit'",
	)
	run, err := runs.Start(testProfile(), task, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunSucceeded)
	completed, err := runs.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !completed.Truncated {
		t.Fatal("run was not marked truncated")
	}

	subscription, err := runs.Subscribe(run.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()
	if !subscription.Truncated {
		t.Fatal("reconnecting subscriber was not told that requested output was dropped")
	}
}

func TestRunnerExecutesSudoTask(t *testing.T) {
	t.Parallel()

	runs := New(Config{
		MaxHistory:     10,
		MaxLogBytes:    4096,
		AllowSudo:      true,
		SudoExecutable: fakeSudo(t),
	})
	task := testTask(
		"88888888-8888-4888-8888-888888888888",
		"Elevated",
		"printf 'elevated output\\n'; if IFS= read -r value; then printf 'leaked:%s\\n' \"$value\"; else printf 'stdin closed\\n'; fi",
	)
	task.RequiresSudo = true
	password := []byte("correct password")
	run, err := runs.Start(testProfile(), task, StartOptions{SudoPassword: password})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunSucceeded)

	completed, err := runs.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !completed.Task.RequiresSudo {
		t.Fatal("sudo flag was not retained in the run snapshot")
	}
	output := retainedOutput(t, runs, run.ID)
	if !strings.Contains(output, "elevated output") || !strings.Contains(output, "stdin closed") {
		t.Fatalf("sudo output = %q, want command output and closed stdin", output)
	}
	if strings.Contains(output, string(password)) {
		t.Fatalf("sudo output exposed password: %q", output)
	}
}

func TestRunnerSudoTaskDiscardsUnconsumedPassword(t *testing.T) {
	t.Parallel()

	runs := New(Config{
		MaxHistory:     10,
		MaxLogBytes:    4096,
		AllowSudo:      true,
		SudoExecutable: fakeSudo(t),
	})
	task := testTask(
		"99999999-9999-4999-8999-999999999999",
		"Passwordless elevated",
		"if IFS= read -r value; then printf 'leaked:%s\\n' \"$value\"; else printf 'stdin closed\\n'; fi",
	)
	task.RequiresSudo = true
	task.Environment["FAKE_SUDO_NOPASSWD"] = "1"
	password := []byte("must not reach command")
	run, err := runs.Start(testProfile(), task, StartOptions{SudoPassword: password})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunSucceeded)

	output := retainedOutput(t, runs, run.ID)
	if !strings.Contains(output, "stdin closed") || strings.Contains(output, string(password)) {
		t.Fatalf("passwordless sudo output = %q, want closed stdin without password", output)
	}
}

func TestRunnerRejectsInvalidSudoCredentials(t *testing.T) {
	t.Parallel()

	runs := New(Config{
		MaxHistory:     10,
		MaxLogBytes:    4096,
		AllowSudo:      true,
		SudoExecutable: fakeSudo(t),
	})
	task := testTask("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Elevated failure", "true")
	task.RequiresSudo = true
	run, err := runs.Start(
		testProfile(),
		task,
		StartOptions{SudoPassword: []byte("incorrect")},
	)
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunFailed)
	if output := retainedOutput(t, runs, run.ID); strings.Contains(output, "incorrect") {
		t.Fatalf("failed sudo output exposed password: %q", output)
	}

	if _, err := runs.Start(testProfile(), task, StartOptions{}); !errors.Is(err, ErrSudoRequired) {
		t.Fatalf("missing password error = %v, want ErrSudoRequired", err)
	}
	if _, err := runs.Start(
		testProfile(),
		task,
		StartOptions{SudoPassword: []byte("line\nbreak")},
	); !errors.Is(err, ErrSudoInvalid) {
		t.Fatalf("invalid password error = %v, want ErrSudoInvalid", err)
	}

	disabledRuns := New(Config{MaxHistory: 10, MaxLogBytes: 4096})
	if _, err := disabledRuns.Start(
		testProfile(),
		task,
		StartOptions{SudoPassword: []byte("correct password")},
	); !errors.Is(err, ErrSudoDisabled) {
		t.Fatalf("disabled sudo error = %v, want ErrSudoDisabled", err)
	}

	ordinaryTask := testTask("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "Ordinary", "true")
	if _, err := runs.Start(
		testProfile(),
		ordinaryTask,
		StartOptions{SudoPassword: []byte("unexpected")},
	); !errors.Is(err, ErrSudoUnexpected) {
		t.Fatalf("unexpected password error = %v, want ErrSudoUnexpected", err)
	}
}

func TestRunnerResolvesParametersWithoutRetainingValues(t *testing.T) {
	t.Parallel()

	runs := New(Config{MaxHistory: 10, MaxLogBytes: 4096})
	task := testTask(
		"cccccccc-cccc-4ccc-8ccc-cccccccccccc",
		"Parameterized",
		`test "$CHANNEL" = stable && test "$REGION" = eu-west && test "$TOKEN" = ephemeral && printf 'parameters accepted\n'`,
	)
	task.Parameters = []domain.TaskParameter{
		{Name: "CHANNEL", Required: true},
		{Name: "REGION", DefaultValue: "eu-west"},
		{Name: "TOKEN", Required: true, Secret: true},
	}

	if _, err := runs.Start(testProfile(), task, StartOptions{ParameterValues: map[string]string{
		"TOKEN": "ephemeral",
	}}); err == nil {
		t.Fatal("Start() without required CHANNEL succeeded")
	}
	run, err := runs.Start(testProfile(), task, StartOptions{ParameterValues: map[string]string{
		"CHANNEL": "stable",
		"TOKEN":   "ephemeral",
	}})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunSucceeded)

	completed, err := runs.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, retained := completed.Task.Environment["TOKEN"]; retained {
		t.Fatal("run snapshot retained a parameter value")
	}
	if len(completed.Task.Parameters) != 3 || completed.Task.Parameters[2].DefaultValue != "" {
		t.Fatalf("run parameter definitions = %#v", completed.Task.Parameters)
	}
	if output := retainedOutput(t, runs, run.ID); !strings.Contains(output, "parameters accepted") {
		t.Fatalf("parameterized output = %q", output)
	}
}

func TestPersistentRunnerReloadsCompletedRunAndEvents(t *testing.T) {
	directory := t.TempDir()
	config := Config{MaxHistory: 10, MaxLogBytes: 4096}
	runs, err := NewPersistent(config, directory)
	if err != nil {
		t.Fatal(err)
	}
	task := testTask(
		"dddddddd-dddd-4ddd-8ddd-dddddddddddd",
		"Persisted",
		`test -n "$TOKEN" && printf 'persisted output\n'`,
	)
	task.Parameters = []domain.TaskParameter{{Name: "TOKEN", Required: true, Secret: true}}
	run, err := runs.Start(testProfile(), task, StartOptions{
		ParameterValues: map[string]string{"TOKEN": "runtime-secret-value"},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, runs, run.ID, domain.RunSucceeded)

	data, err := os.ReadFile(filepath.Join(directory, run.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "runtime-secret-value") {
		t.Fatal("persisted run exposed a secret parameter value")
	}
	info, err := os.Stat(filepath.Join(directory, run.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if permissions := info.Mode().Perm(); permissions != 0o600 {
		t.Fatalf("run history permissions = %o, want 600", permissions)
	}

	reloaded, err := NewPersistent(config, directory)
	if err != nil {
		t.Fatal(err)
	}
	history := reloaded.History(testProfile().ID, task.ID)
	if len(history) != 1 || history[0].Status != domain.RunSucceeded {
		t.Fatalf("reloaded history = %#v", history)
	}
	if output := retainedOutput(t, reloaded, run.ID); !strings.Contains(output, "persisted output") {
		t.Fatalf("reloaded output = %q", output)
	}
	subscription, err := reloaded.Subscribe(run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()
	if !subscription.Complete {
		t.Fatal("completed persisted run returned a live subscription")
	}
}

func TestPersistentRunnerCheckpointsActiveRunOutput(t *testing.T) {
	directory := t.TempDir()
	config := Config{
		MaxHistory:         10,
		MaxLogBytes:        4096,
		CheckpointInterval: 10 * time.Millisecond,
		TerminationGrace:   50 * time.Millisecond,
	}
	runs, err := NewPersistent(config, directory)
	if err != nil {
		t.Fatal(err)
	}
	task := testTask(
		"14141414-1414-4414-8414-141414141414",
		"Active checkpoint",
		`printf 'checkpointed output\n'; sleep 30`,
	)
	task.Parameters = []domain.TaskParameter{}
	run, err := runs.Start(testProfile(), task, StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		shutdownContext, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := runs.Shutdown(shutdownContext); err != nil {
			t.Errorf("clean up active run: %v", err)
		}
	})

	waitForOutput(t, runs, run.ID, "checkpointed output")
	document := waitForPersistedOutput(t, runs.storage, run.ID, "checkpointed output")
	if document.Run.Status != domain.RunRunning {
		t.Fatalf("checkpointed status = %q, want %q", document.Run.Status, domain.RunRunning)
	}

	recoveryDirectory := t.TempDir()
	recoveryStorage, err := newHistoryStore(recoveryDirectory)
	if err != nil {
		t.Fatal(err)
	}
	if err := recoveryStorage.save(document); err != nil {
		t.Fatal(err)
	}
	recovered, err := NewPersistent(config, recoveryDirectory)
	if err != nil {
		t.Fatal(err)
	}
	recoveredRun, err := recovered.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if recoveredRun.Status != domain.RunFailed {
		t.Fatalf("recovered status = %q, want %q", recoveredRun.Status, domain.RunFailed)
	}
	if output := retainedOutput(t, recovered, run.ID); !strings.Contains(output, "checkpointed output") {
		t.Fatalf("recovered output = %q", output)
	}
}

func TestPersistentRunnerMarksInterruptedRunFailed(t *testing.T) {
	directory := t.TempDir()
	storage, err := newHistoryStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	startedAt := time.Now().Add(-time.Minute).UTC()
	run := domain.Run{
		ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee",
		Task: domain.TaskSnapshot{
			ProfileID:   testProfile().ID,
			ProfileName: testProfile().Name,
			TaskID:      "ffffffff-ffff-4fff-8fff-ffffffffffff",
			TaskName:    "Interrupted",
			Environment: map[string]string{},
			Parameters:  []domain.TaskParameter{},
		},
		Status:    domain.RunRunning,
		StartedAt: startedAt,
	}
	snapshot, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.save(historyDocument{
		Run: run,
		Events: []storedEvent{{
			ID: 1, Type: "snapshot", Data: snapshot,
		}},
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewPersistent(Config{MaxHistory: 10, MaxLogBytes: 4096}, directory)
	if err != nil {
		t.Fatal(err)
	}
	completed, err := reloaded.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != domain.RunFailed || completed.EndedAt == nil || completed.PID != nil {
		t.Fatalf("interrupted run = %#v", completed)
	}
	if output := retainedOutput(t, reloaded, run.ID); !strings.Contains(output, "stopped before this run finished") {
		t.Fatalf("interrupted output = %q", output)
	}
}

func waitForPersistedOutput(t *testing.T, storage *historyStore, id, wanted string) historyDocument {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		document, err := storage.load(id)
		if err != nil {
			t.Fatal(err)
		}
		output := storedOutput(t, document)
		if strings.Contains(output, wanted) {
			return document
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("persisted output = %q, want %q", output, wanted)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func storedOutput(t *testing.T, document historyDocument) string {
	t.Helper()
	var output strings.Builder
	for _, event := range document.Events {
		if event.Type != "log" {
			continue
		}
		var entry domain.LogEntry
		if err := json.Unmarshal(event.Data, &entry); err != nil {
			t.Fatal(err)
		}
		output.WriteString(entry.Text)
	}
	return output.String()
}

func retainedOutput(t *testing.T, runs *Runner, id string) string {
	t.Helper()
	subscription, err := runs.Subscribe(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Unsubscribe()

	var output strings.Builder
	for _, event := range subscription.Events {
		if event.Type != "log" {
			continue
		}
		var entry domain.LogEntry
		if err := json.Unmarshal(event.Data, &entry); err != nil {
			t.Fatal(err)
		}
		output.WriteString(entry.Text)
	}
	return output.String()
}

func fakeSudo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sudo")
	script := `#!/bin/sh
if [ "$#" -eq 1 ] && [ "$1" = "-k" ]; then
	exit 0
fi
while [ "$#" -gt 0 ]; do
	case "$1" in
		-S|-k)
			shift
			;;
		-p)
			shift
			shift
			;;
		--preserve-env=*)
			shift
			;;
		--)
			shift
			break
			;;
		*)
			printf 'unsupported sudo argument: %s\n' "$1" >&2
			exit 2
			;;
	esac
done
if [ "${FAKE_SUDO_NOPASSWD:-}" != "1" ]; then
	IFS= read -r password || exit 1
	if [ "$password" != "correct password" ]; then
		printf 'authentication failed\n' >&2
		exit 1
	fi
fi
exec "$@"
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitForStatus(t *testing.T, runs *Runner, id string, wanted domain.RunStatus) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		run, err := runs.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == wanted {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	run, _ := runs.Get(id)
	t.Fatalf("run status = %s, want %s", run.Status, wanted)
}

func testProfile() domain.Profile {
	return domain.Profile{ID: "11111111-1111-4111-8111-111111111111", Name: "Test"}
}

func testTask(id, name, command string) domain.Task {
	return domain.Task{
		ID:          id,
		Name:        name,
		Command:     command,
		Environment: map[string]string{},
		Enabled:     true,
	}
}
