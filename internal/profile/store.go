// Package profile validates and atomically persists TaskPad profiles.
package profile

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"taskpad/internal/domain"
)

var (
	ErrNotFound           = errors.New("profile not found")
	ErrTaskNotFound       = errors.New("task not found")
	ErrPreconditionFailed = errors.New("profile was modified by another request")
)

type Resource struct {
	Profile domain.Profile
	ETag    string
}

type Store struct {
	directory string
	mu        sync.RWMutex
}

type document struct {
	Profile domain.Profile `json:"profile"`
}

func NewStore(directory string) (*Store, error) {
	if strings.TrimSpace(directory) == "" {
		return nil, errors.New("profile directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create profile directory: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return nil, fmt.Errorf("secure profile directory: %w", err)
	}
	return &Store{directory: directory}, nil
}

func DefaultDirectory() (string, error) {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(configDirectory, "taskpad"), nil
}

func (s *Store) List() ([]Resource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.directory)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	resources := make([]Resource, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if domain.ValidateUUID(id) != nil {
			continue
		}
		resource, err := s.readUnlocked(id)
		if err != nil {
			return nil, err
		}
		resources = append(resources, resource)
	}
	slices.SortFunc(resources, func(left, right Resource) int {
		return cmp.Compare(strings.ToLower(left.Profile.Name), strings.ToLower(right.Profile.Name))
	})
	return resources, nil
}

func (s *Store) Get(id string) (Resource, error) {
	if err := domain.ValidateUUID(id); err != nil {
		return Resource{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readUnlocked(id)
}

func (s *Store) Create(input domain.ProfileInput) (Resource, error) {
	if err := domain.ValidateProfileInput(input); err != nil {
		return Resource{}, err
	}
	id, err := domain.NewUUID()
	if err != nil {
		return Resource{}, fmt.Errorf("create profile ID: %w", err)
	}
	now := time.Now().UTC()
	profile := domain.Profile{
		ID:          id,
		Name:        strings.TrimSpace(input.Name),
		Description: strings.TrimSpace(input.Description),
		Tasks:       []domain.Task{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeUnlocked(profile)
}

func (s *Store) Update(id, expectedETag string, input domain.ProfileInput) (Resource, error) {
	if err := domain.ValidateProfileInput(input); err != nil {
		return Resource{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.readUnlocked(id)
	if err != nil {
		return Resource{}, err
	}
	if current.ETag != expectedETag {
		return Resource{}, ErrPreconditionFailed
	}
	current.Profile.Name = strings.TrimSpace(input.Name)
	current.Profile.Description = strings.TrimSpace(input.Description)
	current.Profile.UpdatedAt = time.Now().UTC()
	return s.writeUnlocked(current.Profile)
}

func (s *Store) Delete(id, expectedETag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.readUnlocked(id)
	if err != nil {
		return err
	}
	if current.ETag != expectedETag {
		return ErrPreconditionFailed
	}
	if err := os.Remove(s.path(id)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("delete profile: %w", err)
	}
	return syncDirectory(s.directory)
}

func (s *Store) ListTasks(profileID string) ([]domain.Task, string, error) {
	resource, err := s.Get(profileID)
	if err != nil {
		return nil, "", err
	}
	return resource.Profile.Tasks, resource.ETag, nil
}

func (s *Store) GetTask(profileID, taskID string) (domain.Task, string, error) {
	if domain.ValidateUUID(taskID) != nil {
		return domain.Task{}, "", ErrTaskNotFound
	}
	resource, err := s.Get(profileID)
	if err != nil {
		return domain.Task{}, "", err
	}
	for _, task := range resource.Profile.Tasks {
		if task.ID == taskID {
			return task, resource.ETag, nil
		}
	}
	return domain.Task{}, "", ErrTaskNotFound
}

func (s *Store) CreateTask(profileID, expectedETag string, input domain.TaskInput) (domain.Task, string, error) {
	if err := domain.ValidateTaskInput(input); err != nil {
		return domain.Task{}, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	resource, err := s.readUnlocked(profileID)
	if err != nil {
		return domain.Task{}, "", err
	}
	if resource.ETag != expectedETag {
		return domain.Task{}, "", ErrPreconditionFailed
	}
	id, err := domain.NewUUID()
	if err != nil {
		return domain.Task{}, "", fmt.Errorf("create task ID: %w", err)
	}
	now := time.Now().UTC()
	task := taskFromInput(id, now, now, input)
	resource.Profile.Tasks = append(resource.Profile.Tasks, task)
	resource.Profile.UpdatedAt = now
	updated, err := s.writeUnlocked(resource.Profile)
	if err != nil {
		return domain.Task{}, "", err
	}
	return task, updated.ETag, nil
}

func (s *Store) UpdateTask(profileID, taskID, expectedETag string, input domain.TaskInput) (domain.Task, string, error) {
	if err := domain.ValidateTaskInput(input); err != nil {
		return domain.Task{}, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	resource, err := s.readUnlocked(profileID)
	if err != nil {
		return domain.Task{}, "", err
	}
	if resource.ETag != expectedETag {
		return domain.Task{}, "", ErrPreconditionFailed
	}
	for index, current := range resource.Profile.Tasks {
		if current.ID != taskID {
			continue
		}
		now := time.Now().UTC()
		updatedTask := taskFromInput(current.ID, current.CreatedAt, now, input)
		resource.Profile.Tasks[index] = updatedTask
		resource.Profile.UpdatedAt = now
		updated, err := s.writeUnlocked(resource.Profile)
		if err != nil {
			return domain.Task{}, "", err
		}
		return updatedTask, updated.ETag, nil
	}
	return domain.Task{}, "", ErrTaskNotFound
}

func (s *Store) DeleteTask(profileID, taskID, expectedETag string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resource, err := s.readUnlocked(profileID)
	if err != nil {
		return "", err
	}
	if resource.ETag != expectedETag {
		return "", ErrPreconditionFailed
	}
	for index, task := range resource.Profile.Tasks {
		if task.ID != taskID {
			continue
		}
		resource.Profile.Tasks = slices.Delete(resource.Profile.Tasks, index, index+1)
		resource.Profile.UpdatedAt = time.Now().UTC()
		updated, err := s.writeUnlocked(resource.Profile)
		if err != nil {
			return "", err
		}
		return updated.ETag, nil
	}
	return "", ErrTaskNotFound
}

func (s *Store) ReorderTasks(profileID, expectedETag string, input domain.TaskOrderInput) (Resource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resource, err := s.readUnlocked(profileID)
	if err != nil {
		return Resource{}, err
	}
	if resource.ETag != expectedETag {
		return Resource{}, ErrPreconditionFailed
	}
	if len(input.TaskIDs) != len(resource.Profile.Tasks) {
		return Resource{}, &domain.ValidationError{
			Field:   "taskIds",
			Message: "must contain every task in the profile exactly once",
		}
	}

	tasksByID := make(map[string]domain.Task, len(resource.Profile.Tasks))
	for _, task := range resource.Profile.Tasks {
		tasksByID[task.ID] = task
	}
	orderedTasks := make([]domain.Task, 0, len(input.TaskIDs))
	for _, taskID := range input.TaskIDs {
		task, exists := tasksByID[taskID]
		if !exists {
			return Resource{}, &domain.ValidationError{
				Field:   "taskIds",
				Message: "must contain every task in the profile exactly once",
			}
		}
		orderedTasks = append(orderedTasks, task)
		delete(tasksByID, taskID)
	}
	if slices.Equal(input.TaskIDs, taskIDs(resource.Profile.Tasks)) {
		return resource, nil
	}

	resource.Profile.Tasks = orderedTasks
	resource.Profile.UpdatedAt = time.Now().UTC()
	return s.writeUnlocked(resource.Profile)
}

func taskIDs(tasks []domain.Task) []string {
	ids := make([]string, len(tasks))
	for index, task := range tasks {
		ids[index] = task.ID
	}
	return ids
}

func taskFromInput(id string, createdAt, updatedAt time.Time, input domain.TaskInput) domain.Task {
	environment := maps.Clone(input.Environment)
	if environment == nil {
		environment = map[string]string{}
	}
	tags := slices.Clone(input.Tags)
	if tags == nil {
		tags = []string{}
	}
	for index := range tags {
		tags[index] = strings.TrimSpace(tags[index])
	}
	parameters := slices.Clone(input.Parameters)
	if parameters == nil {
		parameters = []domain.TaskParameter{}
	}
	for index := range parameters {
		parameters[index].Name = strings.TrimSpace(parameters[index].Name)
		parameters[index].Description = strings.TrimSpace(parameters[index].Description)
	}
	return domain.Task{
		ID:                 id,
		Name:               strings.TrimSpace(input.Name),
		Description:        strings.TrimSpace(input.Description),
		Tags:               tags,
		Command:            input.Command,
		WorkingDirectory:   strings.TrimSpace(input.WorkingDirectory),
		Environment:        environment,
		Parameters:         parameters,
		TimeoutSeconds:     input.TimeoutSeconds,
		AskForConfirmation: input.AskForConfirmation,
		RequiresSudo:       input.RequiresSudo,
		Enabled:            input.Enabled,
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}
}

func (s *Store) readUnlocked(id string) (Resource, error) {
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Resource{}, ErrNotFound
		}
		return Resource{}, fmt.Errorf("read profile %s: %w", id, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var stored document
	if err := decoder.Decode(&stored); err != nil {
		return Resource{}, fmt.Errorf("decode profile %s: %w", id, err)
	}
	if err := ensureJSONEnd(decoder); err != nil {
		return Resource{}, fmt.Errorf("decode profile %s: %w", id, err)
	}
	if stored.Profile.ID != id {
		return Resource{}, fmt.Errorf("profile %s has mismatched ID %s", id, stored.Profile.ID)
	}
	if err := domain.ValidateProfile(stored.Profile); err != nil {
		return Resource{}, fmt.Errorf("validate profile %s: %w", id, err)
	}
	return Resource{Profile: stored.Profile, ETag: calculateETag(data)}, nil
}

func (s *Store) writeUnlocked(profile domain.Profile) (Resource, error) {
	if err := domain.ValidateProfile(profile); err != nil {
		return Resource{}, err
	}
	data, err := json.MarshalIndent(document{Profile: profile}, "", "  ")
	if err != nil {
		return Resource{}, fmt.Errorf("encode profile: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWrite(s.directory, s.path(profile.ID), data); err != nil {
		return Resource{}, err
	}
	return Resource{Profile: profile, ETag: calculateETag(data)}, nil
}

func (s *Store) path(id string) string {
	return filepath.Join(s.directory, id+".json")
}

func atomicWrite(directory, destination string, data []byte) (returnErr error) {
	temporary, err := os.CreateTemp(directory, ".taskpad-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary profile: %w", err)
	}
	temporaryName := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryName)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		return fmt.Errorf("secure temporary profile: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		return fmt.Errorf("write temporary profile: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		return fmt.Errorf("sync temporary profile: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary profile: %w", err)
	}
	if err := os.Rename(temporaryName, destination); err != nil {
		return fmt.Errorf("replace profile: %w", err)
	}
	if err := os.Chmod(destination, 0o600); err != nil {
		return fmt.Errorf("secure profile: %w", err)
	}
	return syncDirectory(directory)
}

func syncDirectory(directory string) error {
	handle, err := os.Open(directory)
	if err != nil {
		return fmt.Errorf("open profile directory: %w", err)
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil {
		return fmt.Errorf("sync profile directory: %w", err)
	}
	return nil
}

func ensureJSONEnd(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request must contain exactly one JSON value")
		}
		return err
	}
	return nil
}

func calculateETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}
