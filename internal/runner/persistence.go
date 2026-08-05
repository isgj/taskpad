package runner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"taskpad/internal/domain"
)

type historyStore struct {
	directory string
}

type historyDocument struct {
	Run            domain.Run    `json:"run"`
	Events         []storedEvent `json:"events"`
	DroppedThrough int64         `json:"droppedThrough"`
}

type storedEvent struct {
	ID   int64           `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func newHistoryStore(directory string) (*historyStore, error) {
	if strings.TrimSpace(directory) == "" {
		return nil, errors.New("run history directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create run history directory: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return nil, fmt.Errorf("secure run history directory: %w", err)
	}
	return &historyStore{directory: directory}, nil
}

func (r *Runner) persist(state *runState) error {
	return r.persistState(state, false)
}

func (r *Runner) persistActive(state *runState) error {
	return r.persistState(state, true)
}

func (r *Runner) persistState(state *runState, activeOnly bool) error {
	if r.storage == nil {
		return nil
	}
	state.persistMu.Lock()
	defer state.persistMu.Unlock()

	state.mu.Lock()
	if activeOnly && state.run.Status != domain.RunRunning {
		state.mu.Unlock()
		return nil
	}
	document := historyDocument{
		Run:            state.run,
		Events:         make([]storedEvent, len(state.events)),
		DroppedThrough: state.droppedThrough,
	}
	for index, event := range state.events {
		document.Events[index] = storedEvent{
			ID:   event.ID,
			Type: event.Type,
			Data: slices.Clone(event.Data),
		}
	}
	state.mu.Unlock()
	return r.storage.save(document)
}

func (r *Runner) loadHistory() error {
	documents, err := r.storage.loadAll()
	if err != nil {
		return err
	}
	slices.SortFunc(documents, func(left, right historyDocument) int {
		return left.Run.StartedAt.Compare(right.Run.StartedAt)
	})

	interrupted := make([]*runState, 0)
	for _, document := range documents {
		state := &runState{
			run:            document.Run,
			events:         make([]domain.Event, len(document.Events)),
			droppedThrough: document.DroppedThrough,
			subscribers:    make(map[chan domain.Event]struct{}),
			done:           make(chan struct{}),
		}
		for index, event := range document.Events {
			state.events[index] = domain.Event{ID: event.ID, Type: event.Type, Data: slices.Clone(event.Data)}
			state.nextEventID = max(state.nextEventID, event.ID)
			if event.Type == "log" {
				state.logBytes += len(event.Data)
			}
		}
		if state.run.Status == domain.RunRunning {
			now := time.Now().UTC()
			state.run.Status = domain.RunFailed
			state.run.PID = nil
			state.run.EndedAt = &now
			state.run.ExitCode = nil
			state.appendLogLocked(r.config.MaxLogBytes, domain.LogEntry{
				Stream: "stderr",
				Text:   "TaskPad stopped before this run finished.\n",
			})
			state.appendEventLocked("status", state.run)
			interrupted = append(interrupted, state)
		}
		close(state.done)
		r.runs[state.run.ID] = state
		r.order = append(r.order, state.run.ID)
	}
	r.pruneLocked()
	for _, state := range interrupted {
		if _, retained := r.runs[state.run.ID]; retained {
			if err := r.persist(state); err != nil {
				return fmt.Errorf("record interrupted run %s: %w", state.run.ID, err)
			}
		}
	}
	return nil
}

func (s *historyStore) loadAll() ([]historyDocument, error) {
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		return nil, fmt.Errorf("list run history: %w", err)
	}
	documents := make([]historyDocument, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if domain.ValidateUUID(id) != nil {
			continue
		}
		document, err := s.load(id)
		if err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
	return documents, nil
}

func (s *historyStore) load(id string) (historyDocument, error) {
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		return historyDocument{}, fmt.Errorf("read run history %s: %w", id, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var document historyDocument
	if err := decoder.Decode(&document); err != nil {
		return historyDocument{}, fmt.Errorf("decode run history %s: %w", id, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return historyDocument{}, fmt.Errorf("decode run history %s: document must contain exactly one JSON value", id)
	}
	if err := validateHistoryDocument(id, &document); err != nil {
		return historyDocument{}, fmt.Errorf("validate run history %s: %w", id, err)
	}
	return document, nil
}

func validateHistoryDocument(id string, document *historyDocument) error {
	if document.Run.ID != id {
		return fmt.Errorf("mismatched run ID %q", document.Run.ID)
	}
	if document.Run.StartedAt.IsZero() {
		return errors.New("startedAt is required")
	}
	switch document.Run.Status {
	case domain.RunRunning, domain.RunSucceeded, domain.RunFailed, domain.RunCanceled, domain.RunTimedOut:
	default:
		return fmt.Errorf("invalid status %q", document.Run.Status)
	}
	if document.Run.Task.Environment == nil {
		return errors.New("run.task.environment must be an object")
	}
	if document.Run.Task.Parameters == nil {
		return errors.New("run.task.parameters must be an array")
	}
	if document.Events == nil {
		return errors.New("events must be an array")
	}
	previousID := int64(0)
	for index, event := range document.Events {
		if event.ID <= previousID {
			return fmt.Errorf("events[%d].id must be strictly increasing", index)
		}
		if strings.TrimSpace(event.Type) == "" {
			return fmt.Errorf("events[%d].type is required", index)
		}
		if !json.Valid(event.Data) {
			return fmt.Errorf("events[%d].data must be valid JSON", index)
		}
		previousID = event.ID
	}
	if document.DroppedThrough < 0 || document.DroppedThrough > previousID {
		return errors.New("droppedThrough is outside the event range")
	}
	return nil
}

func (s *historyStore) save(document historyDocument) error {
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("encode run history: %w", err)
	}
	data = append(data, '\n')
	return atomicWriteHistory(s.directory, s.path(document.Run.ID), data)
}

func (s *historyStore) remove(id string) error {
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove run history: %w", err)
	}
	return syncHistoryDirectory(s.directory)
}

func (s *historyStore) path(id string) string {
	return filepath.Join(s.directory, id+".json")
}

func atomicWriteHistory(directory, destination string, data []byte) (returnErr error) {
	temporary, err := os.CreateTemp(directory, ".taskpad-run-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary run history: %w", err)
	}
	temporaryName := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryName)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		return fmt.Errorf("secure temporary run history: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		return fmt.Errorf("write temporary run history: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		return fmt.Errorf("sync temporary run history: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary run history: %w", err)
	}
	if err := os.Rename(temporaryName, destination); err != nil {
		return fmt.Errorf("replace run history: %w", err)
	}
	if err := os.Chmod(destination, 0o600); err != nil {
		return fmt.Errorf("secure run history: %w", err)
	}
	return syncHistoryDirectory(directory)
}

func syncHistoryDirectory(directory string) error {
	handle, err := os.Open(directory)
	if err != nil {
		return fmt.Errorf("open run history directory: %w", err)
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil {
		return fmt.Errorf("sync run history directory: %w", err)
	}
	return nil
}
