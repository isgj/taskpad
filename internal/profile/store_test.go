package profile

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"taskpad/internal/domain"
)

func TestStoreProfileAndTaskCRUD(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	store, err := NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(domain.ProfileInput{Name: "Development", Description: "Local tools"})
	if err != nil {
		t.Fatal(err)
	}
	if domain.ValidateUUID(created.Profile.ID) != nil {
		t.Fatalf("created non-canonical profile ID %q", created.Profile.ID)
	}
	info, err := os.Stat(store.path(created.Profile.ID))
	if err != nil {
		t.Fatal(err)
	}
	if permissions := info.Mode().Perm(); permissions != 0o600 {
		t.Fatalf("profile permissions = %o, want 600", permissions)
	}
	task, taskETag, err := store.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name:               "Build",
		Command:            "go test ./...",
		Tags:               []string{" Go ", "CI"},
		Environment:        map[string]string{"CGO_ENABLED": "0"},
		TimeoutSeconds:     60,
		AskForConfirmation: true,
		RequiresSudo:       true,
		Enabled:            true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if taskETag == created.ETag {
		t.Fatal("task creation did not change the profile ETag")
	}
	if !slices.Equal(task.Tags, []string{"Go", "CI"}) {
		t.Fatalf("created task tags = %v, want [Go CI]", task.Tags)
	}
	storedTask, _, err := store.GetTask(created.Profile.ID, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !storedTask.AskForConfirmation {
		t.Fatal("created task did not retain askForConfirmation")
	}
	if !storedTask.RequiresSudo {
		t.Fatal("created task did not retain requiresSudo")
	}
	if _, _, err := store.UpdateTask(created.Profile.ID, task.ID, created.ETag, domain.TaskInput{
		Name: "Build", Command: "true", Enabled: true,
	}); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("stale update error = %v, want ErrPreconditionFailed", err)
	}

	updatedTask, updatedETag, err := store.UpdateTask(created.Profile.ID, task.ID, taskETag, domain.TaskInput{
		Name: "Test", Command: "go test -race ./...", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updatedTask.Name != "Test" {
		t.Fatalf("updated task name = %q, want Test", updatedTask.Name)
	}
	if _, err := store.DeleteTask(created.Profile.ID, task.ID, updatedETag); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTaskClonesEnvironment(t *testing.T) {
	t.Parallel()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(domain.ProfileInput{Name: "Environment ownership"})
	if err != nil {
		t.Fatal(err)
	}
	environment := map[string]string{"MODE": "original"}
	task, _, err := store.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name:        "Clone environment",
		Command:     "true",
		Environment: environment,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	environment["MODE"] = "mutated"
	if got := task.Environment["MODE"]; got != "original" {
		t.Fatalf("created task environment = %q, want original", got)
	}
}

func TestStoreReordersTasks(t *testing.T) {
	t.Parallel()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	resource, err := store.Create(domain.ProfileInput{Name: "Ordered tasks"})
	if err != nil {
		t.Fatal(err)
	}
	tasks := make([]domain.Task, 0, 3)
	for _, name := range []string{"Build", "Test", "Deploy"} {
		task, etag, err := store.CreateTask(resource.Profile.ID, resource.ETag, domain.TaskInput{
			Name: name, Command: "true", Enabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		tasks = append(tasks, task)
		resource.ETag = etag
	}

	originalETag := resource.ETag
	orderedIDs := []string{tasks[2].ID, tasks[0].ID, tasks[1].ID}
	reordered, err := store.ReorderTasks(resource.Profile.ID, originalETag, domain.TaskOrderInput{TaskIDs: orderedIDs})
	if err != nil {
		t.Fatal(err)
	}
	if reordered.ETag == originalETag {
		t.Fatal("task reorder did not change the profile ETag")
	}
	if got := taskIDs(reordered.Profile.Tasks); !slices.Equal(got, orderedIDs) {
		t.Fatalf("reordered task IDs = %v, want %v", got, orderedIDs)
	}

	_, err = store.ReorderTasks(resource.Profile.ID, reordered.ETag, domain.TaskOrderInput{
		TaskIDs: []string{tasks[0].ID, tasks[0].ID, tasks[1].ID},
	})
	var validationError *domain.ValidationError
	if !errors.As(err, &validationError) || validationError.Field != "taskIds" {
		t.Fatalf("duplicate task reorder error = %v, want taskIds validation error", err)
	}
	if _, err := store.ReorderTasks(resource.Profile.ID, originalETag, domain.TaskOrderInput{TaskIDs: orderedIDs}); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("stale reorder error = %v, want ErrPreconditionFailed", err)
	}
}

func TestStoreRejectsUnknownJSONFields(t *testing.T) {
	t.Parallel()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(domain.ProfileInput{Name: "Strict"})
	if err != nil {
		t.Fatal(err)
	}
	file := store.path(created.Profile.ID)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(string(data), `"profile": {`, `"unknown": true, "profile": {`, 1)
	if err := os.WriteFile(file, []byte(modified), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(created.Profile.ID); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("Get() error = %v, want unknown field validation error", err)
	}
}
