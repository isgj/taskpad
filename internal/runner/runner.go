// Package runner executes command tasks and retains bounded run events and history.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"taskpad/internal/domain"
)

var (
	ErrRunNotFound    = errors.New("run not found")
	ErrTaskRunning    = errors.New("task already has an active run")
	ErrTaskDisabled   = errors.New("task is disabled")
	ErrRunNotRunning  = errors.New("run is not active")
	ErrSudoDisabled   = errors.New("sudo tasks are disabled")
	ErrSudoRequired   = errors.New("sudo password is required")
	ErrSudoUnexpected = errors.New("sudo password was provided for a task that does not require it")
	ErrSudoInvalid    = errors.New("sudo password must be at most 4096 bytes and contain no NUL bytes or line breaks")
	ErrShuttingDown   = errors.New("task runner is shutting down")
	errCanceled       = errors.New("run canceled")
	errTimedOut       = errors.New("run timed out")
)

type Config struct {
	MaxHistory         int
	MaxLogBytes        int
	SubscriberQueue    int
	CheckpointInterval time.Duration
	TerminationGrace   time.Duration
	AllowSudo          bool
	SudoExecutable     string
}

type StartOptions struct {
	SudoPassword    []byte
	ParameterValues map[string]string
}

type Subscription struct {
	Events      []domain.Event
	Truncated   bool
	OldestID    int64
	Complete    bool
	Updates     <-chan domain.Event
	Unsubscribe func()
}

type Runner struct {
	config Config

	mu       sync.RWMutex
	runs     map[string]*runState
	order    []string
	active   map[string]string
	storage  *historyStore
	stopping bool
}

type runState struct {
	mu                   sync.Mutex
	persistMu            sync.Mutex
	checkpointTimer      *time.Timer
	checkpointDirty      bool
	run                  domain.Run
	events               []domain.Event
	logBytes             int
	droppedThrough       int64
	nextEventID          int64
	subscribers          map[chan domain.Event]struct{}
	cancel               context.CancelCauseFunc
	done                 chan struct{}
	executionEnvironment map[string]string
}

func New(config Config) *Runner {
	if config.MaxHistory <= 0 {
		config.MaxHistory = 100
	}
	if config.MaxLogBytes <= 0 {
		config.MaxLogBytes = 1024 * 1024
	}
	if config.SubscriberQueue <= 0 {
		config.SubscriberQueue = 128
	}
	if config.CheckpointInterval <= 0 {
		config.CheckpointInterval = time.Second
	}
	if config.TerminationGrace <= 0 {
		config.TerminationGrace = 2 * time.Second
	}
	if config.SudoExecutable == "" {
		config.SudoExecutable = "sudo"
	}
	return &Runner{
		config: config,
		runs:   make(map[string]*runState),
		active: make(map[string]string),
	}
}

func NewPersistent(config Config, directory string) (*Runner, error) {
	storage, err := newHistoryStore(directory)
	if err != nil {
		return nil, err
	}
	runner := New(config)
	runner.storage = storage
	if err := runner.loadHistory(); err != nil {
		return nil, err
	}
	return runner, nil
}

func (r *Runner) Start(profile domain.Profile, task domain.Task, options StartOptions) (domain.Run, error) {
	if !task.Enabled {
		return domain.Run{}, ErrTaskDisabled
	}
	switch {
	case task.RequiresSudo && !r.config.AllowSudo:
		return domain.Run{}, ErrSudoDisabled
	case task.RequiresSudo && len(options.SudoPassword) == 0:
		return domain.Run{}, ErrSudoRequired
	case !task.RequiresSudo && len(options.SudoPassword) > 0:
		return domain.Run{}, ErrSudoUnexpected
	case task.RequiresSudo && invalidSudoPassword(options.SudoPassword):
		return domain.Run{}, ErrSudoInvalid
	}
	parameterValues, err := domain.ResolveTaskParameters(task.Parameters, options.ParameterValues)
	if err != nil {
		return domain.Run{}, err
	}
	id, err := domain.NewUUID()
	if err != nil {
		return domain.Run{}, fmt.Errorf("create run ID: %w", err)
	}
	key := taskKey(profile.ID, task.ID)
	r.mu.Lock()
	if r.stopping {
		r.mu.Unlock()
		return domain.Run{}, ErrShuttingDown
	}
	if _, exists := r.active[key]; exists {
		r.mu.Unlock()
		return domain.Run{}, ErrTaskRunning
	}

	environment := maps.Clone(task.Environment)
	if environment == nil {
		environment = make(map[string]string)
	}
	maps.Copy(environment, parameterValues)

	run := domain.Run{
		ID: id,
		Task: domain.TaskSnapshot{
			ProfileID:        profile.ID,
			ProfileName:      profile.Name,
			TaskID:           task.ID,
			TaskName:         task.Name,
			Description:      task.Description,
			Command:          task.Command,
			WorkingDirectory: task.WorkingDirectory,
			Environment:      maps.Clone(task.Environment),
			Parameters:       slices.Clone(task.Parameters),
			TimeoutSeconds:   task.TimeoutSeconds,
			RequiresSudo:     task.RequiresSudo,
		},
		Status:    domain.RunRunning,
		StartedAt: time.Now().UTC(),
	}
	state := &runState{
		run:                  run,
		subscribers:          make(map[chan domain.Event]struct{}),
		done:                 make(chan struct{}),
		executionEnvironment: environment,
	}
	baseContext, cancel := context.WithCancelCause(context.Background())
	state.cancel = cancel
	state.appendEventLocked("snapshot", run)
	r.runs[id] = state
	r.order = append(r.order, id)
	r.active[key] = id
	r.mu.Unlock()
	if err := r.persist(state); err != nil {
		r.mu.Lock()
		delete(r.runs, id)
		delete(r.active, key)
		r.order = slices.DeleteFunc(r.order, func(candidate string) bool { return candidate == id })
		r.mu.Unlock()
		clear(environment)
		return domain.Run{}, err
	}
	r.mu.Lock()
	r.pruneLocked()
	r.mu.Unlock()

	sudoPassword := slices.Clone(options.SudoPassword)
	go r.execute(state, key, baseContext, cancel, sudoPassword)
	return run, nil
}

func (r *Runner) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	r.stopping = true
	states := make([]*runState, 0, len(r.active))
	for _, id := range r.active {
		if state := r.runs[id]; state != nil {
			states = append(states, state)
		}
	}
	r.mu.Unlock()

	doneChannels := make([]<-chan struct{}, 0, len(states))
	for _, state := range states {
		state.mu.Lock()
		if state.cancel != nil {
			state.cancel(errCanceled)
		}
		doneChannels = append(doneChannels, state.done)
		state.mu.Unlock()
	}

	for _, done := range doneChannels {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (r *Runner) Get(id string) (domain.Run, error) {
	r.mu.RLock()
	state, ok := r.runs[id]
	r.mu.RUnlock()
	if !ok {
		return domain.Run{}, ErrRunNotFound
	}
	return state.snapshot(), nil
}

func (r *Runner) History(profileID, taskID string) []domain.Run {
	r.mu.RLock()
	states := make([]*runState, 0, len(r.order))
	for _, id := range slices.Backward(r.order) {
		if state, ok := r.runs[id]; ok {
			states = append(states, state)
		}
	}
	r.mu.RUnlock()

	runs := make([]domain.Run, 0, len(states))
	for _, state := range states {
		run := state.snapshot()
		if run.Task.ProfileID == profileID && run.Task.TaskID == taskID {
			runs = append(runs, run)
		}
	}
	return runs
}

func (r *Runner) Cancel(id string) error {
	r.mu.RLock()
	state, ok := r.runs[id]
	r.mu.RUnlock()
	if !ok {
		return ErrRunNotFound
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.run.Status != domain.RunRunning || state.cancel == nil {
		return ErrRunNotRunning
	}
	state.cancel(errCanceled)
	return nil
}

func (r *Runner) Subscribe(id string, afterID int64) (Subscription, error) {
	r.mu.RLock()
	state, ok := r.runs[id]
	r.mu.RUnlock()
	if !ok {
		return Subscription{}, ErrRunNotFound
	}

	updates := make(chan domain.Event, r.config.SubscriberQueue)
	state.mu.Lock()
	complete := state.run.Status != domain.RunRunning
	oldestID := state.nextEventID + 1
	if len(state.events) > 0 {
		oldestID = state.events[0].ID
	}
	truncated := afterID > 0 && afterID < state.droppedThrough
	if truncated {
		oldestID = state.droppedThrough + 1
	}
	events := make([]domain.Event, 0, len(state.events))
	for _, event := range state.events {
		if event.ID > afterID && (!truncated || event.ID >= oldestID) {
			events = append(events, event)
		}
	}
	if complete {
		close(updates)
	} else {
		state.subscribers[updates] = struct{}{}
	}
	state.mu.Unlock()

	var once sync.Once
	return Subscription{
		Events:    events,
		Truncated: truncated,
		OldestID:  oldestID,
		Complete:  complete,
		Updates:   updates,
		Unsubscribe: func() {
			once.Do(func() {
				state.mu.Lock()
				if _, exists := state.subscribers[updates]; exists {
					delete(state.subscribers, updates)
					close(updates)
				}
				state.mu.Unlock()
			})
		},
	}, nil
}

func (r *Runner) finish(state *runState, activeKey string, status domain.RunStatus, exitCode *int, runErr error) {
	state.mu.Lock()
	if state.checkpointTimer != nil {
		state.checkpointTimer.Stop()
		state.checkpointTimer = nil
	}
	state.checkpointDirty = false
	if runErr != nil && state.run.PID == nil {
		state.appendLogLocked(r.config.MaxLogBytes, domain.LogEntry{Stream: "stderr", Text: runErr.Error() + "\n"})
	}
	now := time.Now().UTC()
	state.run.Status = status
	state.run.EndedAt = &now
	state.run.ExitCode = exitCode
	state.run.PID = nil
	state.cancel = nil
	state.appendEventLocked("status", state.run)
	close(state.done)
	state.mu.Unlock()
	if err := r.persist(state); err != nil {
		slog.Error("persist completed run", "run_id", state.run.ID, "error", err)
	}

	r.mu.Lock()
	if r.active[activeKey] == state.run.ID {
		delete(r.active, activeKey)
	}
	r.pruneLocked()
	r.mu.Unlock()
}

func (r *Runner) pruneLocked() {
	for len(r.order) > r.config.MaxHistory {
		removeIndex := -1
		for index, id := range r.order {
			state := r.runs[id]
			if state != nil && state.snapshot().Status != domain.RunRunning {
				removeIndex = index
				break
			}
		}
		if removeIndex < 0 {
			return
		}
		delete(r.runs, r.order[removeIndex])
		if r.storage != nil {
			if err := r.storage.remove(r.order[removeIndex]); err != nil {
				slog.Error("remove pruned run history", "run_id", r.order[removeIndex], "error", err)
			}
		}
		r.order = slices.Delete(r.order, removeIndex, removeIndex+1)
	}
}

type runLogWriter struct {
	runner *Runner
	state  *runState
	stream string
}

func (w runLogWriter) Write(data []byte) (int, error) {
	if len(data) > 0 {
		w.runner.appendLog(w.state, domain.LogEntry{Stream: w.stream, Text: string(data)})
	}
	return len(data), nil
}

func (s *runState) snapshot() domain.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run
}

func (r *Runner) appendLog(state *runState, entry domain.LogEntry) {
	state.mu.Lock()
	state.appendLogLocked(r.config.MaxLogBytes, entry)
	if r.storage != nil {
		state.checkpointDirty = true
		r.scheduleCheckpointLocked(state)
	}
	state.mu.Unlock()
}

func (r *Runner) scheduleCheckpointLocked(state *runState) {
	if r.storage == nil || state.checkpointTimer != nil || state.run.Status != domain.RunRunning {
		return
	}
	state.checkpointTimer = time.AfterFunc(r.config.CheckpointInterval, func() {
		r.checkpoint(state)
	})
}

func (r *Runner) checkpoint(state *runState) {
	state.mu.Lock()
	state.checkpointDirty = false
	state.mu.Unlock()

	err := r.persistActive(state)
	if err != nil {
		slog.Error("unable to checkpoint active run", "run_id", state.run.ID, "error", err)
	}

	state.mu.Lock()
	state.checkpointTimer = nil
	if err != nil || state.checkpointDirty {
		r.scheduleCheckpointLocked(state)
	}
	state.mu.Unlock()
}

func (s *runState) appendLogLocked(maxBytes int, entry domain.LogEntry) {
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	s.appendRawEventLocked("log", data)
	s.logBytes += len(data)

	wasTruncated := s.run.Truncated
	for s.logBytes > maxBytes {
		removed := false
		for index, event := range s.events {
			if event.Type != "log" {
				continue
			}
			s.logBytes -= len(event.Data)
			s.droppedThrough = max(s.droppedThrough, event.ID)
			s.events = slices.Delete(s.events, index, index+1)
			removed = true
			break
		}
		if !removed {
			break
		}
		s.run.Truncated = true
	}
	if !wasTruncated && s.run.Truncated {
		s.appendEventLocked("truncated", map[string]string{"reason": "retained log limit exceeded"})
	}
}

func (s *runState) appendEventLocked(eventType string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	s.appendRawEventLocked(eventType, data)
}

func (s *runState) appendRawEventLocked(eventType string, data []byte) {
	s.nextEventID++
	event := domain.Event{ID: s.nextEventID, Type: eventType, Data: data}
	s.events = append(s.events, event)
	for subscriber := range s.subscribers {
		select {
		case subscriber <- event:
		default:
			delete(s.subscribers, subscriber)
			close(subscriber)
		}
	}
}

func taskKey(profileID, taskID string) string {
	return profileID + "/" + taskID
}
