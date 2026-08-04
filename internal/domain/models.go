// Package domain defines TaskPad's persisted profiles, command tasks, and immutable run records.
package domain

import "time"

type Profile struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tasks       []Task    `json:"tasks"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Task struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	Tags               []string          `json:"tags"`
	Command            string            `json:"command"`
	WorkingDirectory   string            `json:"workingDirectory"`
	Environment        map[string]string `json:"environment"`
	Parameters         []TaskParameter   `json:"parameters"`
	TimeoutSeconds     int               `json:"timeoutSeconds"`
	AskForConfirmation bool              `json:"askForConfirmation"`
	RequiresSudo       bool              `json:"requiresSudo"`
	Enabled            bool              `json:"enabled"`
	CreatedAt          time.Time         `json:"createdAt"`
	UpdatedAt          time.Time         `json:"updatedAt"`
}

// TaskParameter describes a value requested immediately before a task starts.
// Values are exposed to the command as environment variables and are never
// included in persisted run snapshots.
type TaskParameter struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	DefaultValue string `json:"defaultValue"`
	Required     bool   `json:"required"`
	Secret       bool   `json:"secret"`
}

type ProfileInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type TaskInput struct {
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	Tags               []string          `json:"tags"`
	Command            string            `json:"command"`
	WorkingDirectory   string            `json:"workingDirectory"`
	Environment        map[string]string `json:"environment"`
	Parameters         []TaskParameter   `json:"parameters"`
	TimeoutSeconds     int               `json:"timeoutSeconds"`
	AskForConfirmation bool              `json:"askForConfirmation"`
	RequiresSudo       bool              `json:"requiresSudo"`
	Enabled            bool              `json:"enabled"`
}

type TaskOrderInput struct {
	TaskIDs []string `json:"taskIds"`
}

type TaskSnapshot struct {
	ProfileID        string            `json:"profileId"`
	ProfileName      string            `json:"profileName"`
	TaskID           string            `json:"taskId"`
	TaskName         string            `json:"taskName"`
	Description      string            `json:"description"`
	Command          string            `json:"command"`
	WorkingDirectory string            `json:"workingDirectory"`
	Environment      map[string]string `json:"environment"`
	Parameters       []TaskParameter   `json:"parameters"`
	TimeoutSeconds   int               `json:"timeoutSeconds"`
	RequiresSudo     bool              `json:"requiresSudo"`
}

type RunStatus string

const (
	RunRunning   RunStatus = "running"
	RunSucceeded RunStatus = "succeeded"
	RunFailed    RunStatus = "failed"
	RunCanceled  RunStatus = "canceled"
	RunTimedOut  RunStatus = "timed_out"
)

type Run struct {
	ID        string       `json:"id"`
	Task      TaskSnapshot `json:"task"`
	Status    RunStatus    `json:"status"`
	PID       *int         `json:"pid"`
	StartedAt time.Time    `json:"startedAt"`
	EndedAt   *time.Time   `json:"endedAt"`
	ExitCode  *int         `json:"exitCode"`
	Truncated bool         `json:"truncated"`
}

type LogEntry struct {
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

type Event struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	Data []byte `json:"-"`
}
