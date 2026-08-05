// Package api exposes TaskPad's versioned JSON and Server-Sent Events API.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"taskpad/internal/domain"
	"taskpad/internal/profile"
	"taskpad/internal/runner"
)

const (
	maxRequestBody       = 1024 * 1024
	maxSudoPasswordBytes = 4096
)

type Server struct {
	profiles *profile.Store
	runs     *runner.Runner
}

type profileResource struct {
	Profile domain.Profile `json:"profile"`
	ETag    string         `json:"etag"`
}

type taskResource struct {
	Task domain.Task `json:"task"`
	ETag string      `json:"etag"`
}

type startRunInput struct {
	SudoPassword string            `json:"sudoPassword,omitempty"`
	Parameters   map[string]string `json:"parameters,omitempty"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func New(profiles *profile.Store, runs *runner.Runner) *Server {
	return &Server{profiles: profiles, runs: runs}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/profiles", s.listProfiles)
	mux.HandleFunc("POST /api/v1/profiles", s.createProfile)
	mux.HandleFunc("GET /api/v1/profiles/{profileID}", s.getProfile)
	mux.HandleFunc("PUT /api/v1/profiles/{profileID}", s.updateProfile)
	mux.HandleFunc("DELETE /api/v1/profiles/{profileID}", s.deleteProfile)
	mux.HandleFunc("GET /api/v1/profiles/{profileID}/tasks", s.listTasks)
	mux.HandleFunc("POST /api/v1/profiles/{profileID}/tasks", s.createTask)
	mux.HandleFunc("PUT /api/v1/profiles/{profileID}/tasks/order", s.reorderTasks)
	mux.HandleFunc("GET /api/v1/profiles/{profileID}/tasks/{taskID}", s.getTask)
	mux.HandleFunc("PUT /api/v1/profiles/{profileID}/tasks/{taskID}", s.updateTask)
	mux.HandleFunc("DELETE /api/v1/profiles/{profileID}/tasks/{taskID}", s.deleteTask)
	mux.HandleFunc("POST /api/v1/profiles/{profileID}/tasks/{taskID}/runs", s.startRun)
	mux.HandleFunc("GET /api/v1/profiles/{profileID}/tasks/{taskID}/runs", s.runHistory)
	mux.HandleFunc("GET /api/v1/runs/{runID}", s.getRun)
	mux.HandleFunc("DELETE /api/v1/runs/{runID}", s.cancelRun)
	mux.HandleFunc("GET /api/v1/runs/{runID}/events", s.runEvents)
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "API route not found", "")
	})
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listProfiles(w http.ResponseWriter, _ *http.Request) {
	resources, err := s.profiles.List()
	if err != nil {
		s.internalError(w, err)
		return
	}
	response := make([]profileResource, 0, len(resources))
	for _, resource := range resources {
		response = append(response, profileResource{Profile: resource.Profile, ETag: resource.ETag})
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": response})
}

func (s *Server) createProfile(w http.ResponseWriter, request *http.Request) {
	var input domain.ProfileInput
	if !decodeRequest(w, request, &input) {
		return
	}
	resource, err := s.profiles.Create(input)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", resource.ETag)
	writeJSON(w, http.StatusCreated, profileResource{Profile: resource.Profile, ETag: resource.ETag})
}

func (s *Server) getProfile(w http.ResponseWriter, request *http.Request) {
	resource, err := s.profiles.Get(request.PathValue("profileID"))
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", resource.ETag)
	writeJSON(w, http.StatusOK, profileResource{Profile: resource.Profile, ETag: resource.ETag})
}

func (s *Server) updateProfile(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	var input domain.ProfileInput
	if !decodeRequest(w, request, &input) {
		return
	}
	resource, err := s.profiles.Update(request.PathValue("profileID"), etag, input)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", resource.ETag)
	writeJSON(w, http.StatusOK, profileResource{Profile: resource.Profile, ETag: resource.ETag})
}

func (s *Server) deleteProfile(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	if err := s.profiles.Delete(request.PathValue("profileID"), etag); err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTasks(w http.ResponseWriter, request *http.Request) {
	tasks, etag, err := s.profiles.ListTasks(request.PathValue("profileID"))
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", etag)
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks, "etag": etag})
}

func (s *Server) createTask(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	var input domain.TaskInput
	if !decodeRequest(w, request, &input) {
		return
	}
	task, updatedETag, err := s.profiles.CreateTask(request.PathValue("profileID"), etag, input)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", updatedETag)
	writeJSON(w, http.StatusCreated, taskResource{Task: task, ETag: updatedETag})
}

func (s *Server) reorderTasks(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	var input domain.TaskOrderInput
	if !decodeRequest(w, request, &input) {
		return
	}
	resource, err := s.profiles.ReorderTasks(request.PathValue("profileID"), etag, input)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", resource.ETag)
	writeJSON(w, http.StatusOK, profileResource{Profile: resource.Profile, ETag: resource.ETag})
}

func (s *Server) getTask(w http.ResponseWriter, request *http.Request) {
	task, etag, err := s.profiles.GetTask(request.PathValue("profileID"), request.PathValue("taskID"))
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", etag)
	writeJSON(w, http.StatusOK, taskResource{Task: task, ETag: etag})
}

func (s *Server) updateTask(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	var input domain.TaskInput
	if !decodeRequest(w, request, &input) {
		return
	}
	task, updatedETag, err := s.profiles.UpdateTask(
		request.PathValue("profileID"),
		request.PathValue("taskID"),
		etag,
		input,
	)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", updatedETag)
	writeJSON(w, http.StatusOK, taskResource{Task: task, ETag: updatedETag})
}

func (s *Server) deleteTask(w http.ResponseWriter, request *http.Request) {
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	updatedETag, err := s.profiles.DeleteTask(
		request.PathValue("profileID"),
		request.PathValue("taskID"),
		etag,
	)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.Header().Set("ETag", updatedETag)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) startRun(w http.ResponseWriter, request *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	etag, ok := requireETag(w, request)
	if !ok {
		return
	}
	var input startRunInput
	if !decodeRequest(w, request, &input) {
		return
	}
	if len(input.SudoPassword) > maxSudoPasswordBytes {
		writeError(
			w,
			http.StatusBadRequest,
			"validation_error",
			fmt.Sprintf("must be at most %d bytes", maxSudoPasswordBytes),
			"sudoPassword",
		)
		return
	}
	resource, err := s.profiles.Get(request.PathValue("profileID"))
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	if resource.ETag != etag {
		s.writeDomainError(w, profile.ErrPreconditionFailed)
		return
	}
	var task domain.Task
	found := false
	for _, candidate := range resource.Profile.Tasks {
		if candidate.ID == request.PathValue("taskID") {
			task = candidate
			found = true
			break
		}
	}
	if !found {
		s.writeDomainError(w, profile.ErrTaskNotFound)
		return
	}
	sudoPassword := []byte(input.SudoPassword)
	input.SudoPassword = ""
	defer clear(sudoPassword)
	run, err := s.runs.Start(
		resource.Profile,
		task,
		runner.StartOptions{SudoPassword: sudoPassword, ParameterValues: input.Parameters},
	)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

func (s *Server) runHistory(w http.ResponseWriter, request *http.Request) {
	if _, _, err := s.profiles.GetTask(request.PathValue("profileID"), request.PathValue("taskID")); err != nil {
		s.writeDomainError(w, err)
		return
	}
	runs := s.runs.History(request.PathValue("profileID"), request.PathValue("taskID"))
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) getRun(w http.ResponseWriter, request *http.Request) {
	run, err := s.runs.Get(request.PathValue("runID"))
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) cancelRun(w http.ResponseWriter, request *http.Request) {
	if err := s.runs.Cancel(request.PathValue("runID")); err != nil {
		s.writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) runEvents(w http.ResponseWriter, request *http.Request) {
	afterID, err := parseLastEventID(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_last_event_id", err.Error(), "")
		return
	}
	subscription, err := s.runs.Subscribe(request.PathValue("runID"), afterID)
	if err != nil {
		s.writeDomainError(w, err)
		return
	}
	defer subscription.Unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)

	if subscription.Truncated {
		data, _ := json.Marshal(map[string]string{"reason": "requested events are no longer retained"})
		if !writeSSE(w, domain.Event{ID: subscription.OldestID - 1, Type: "truncated", Data: data}) {
			return
		}
	}
	for _, event := range subscription.Events {
		if !writeSSE(w, event) {
			return
		}
	}
	if err := controller.Flush(); err != nil {
		return
	}
	if subscription.Complete {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-request.Context().Done():
			return
		case event, open := <-subscription.Updates:
			if !open || !writeSSE(w, event) {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case timestamp := <-heartbeat.C:
			if _, err := fmt.Fprintf(w, ": heartbeat %d\n\n", timestamp.Unix()); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}

func writeSSE(writer io.Writer, event domain.Event) bool {
	if _, err := fmt.Fprintf(writer, "id: %d\nevent: %s\n", event.ID, event.Type); err != nil {
		return false
	}
	for _, line := range bytes.Split(event.Data, []byte{'\n'}) {
		if _, err := fmt.Fprintf(writer, "data: %s\n", line); err != nil {
			return false
		}
	}
	_, err := io.WriteString(writer, "\n")
	return err == nil
}

func parseLastEventID(request *http.Request) (int64, error) {
	value := strings.TrimSpace(request.Header.Get("Last-Event-ID"))
	if queryValue := strings.TrimSpace(request.URL.Query().Get("lastEventId")); value == "" {
		value = queryValue
	}
	if value == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 0 {
		return 0, errors.New("Last-Event-ID must be a non-negative integer")
	}
	return id, nil
}

func decodeRequest(w http.ResponseWriter, request *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json", "")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, request.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "Request body must not exceed 1 MiB", "")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON with no unknown fields", "")
		}
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain exactly one JSON value", "")
		return false
	}
	return true
}

func requireETag(w http.ResponseWriter, request *http.Request) (string, bool) {
	etag := strings.TrimSpace(request.Header.Get("If-Match"))
	if etag == "" {
		writeError(w, http.StatusPreconditionRequired, "precondition_required", "If-Match is required", "")
		return "", false
	}
	return etag, true
}

func (s *Server) writeDomainError(w http.ResponseWriter, err error) {
	var validationError *domain.ValidationError
	switch {
	case errors.As(err, &validationError):
		writeError(w, http.StatusBadRequest, "validation_error", validationError.Message, validationError.Field)
	case errors.Is(err, profile.ErrNotFound), errors.Is(err, profile.ErrTaskNotFound), errors.Is(err, runner.ErrRunNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error(), "")
	case errors.Is(err, profile.ErrPreconditionFailed):
		writeError(w, http.StatusPreconditionFailed, "stale_edit", err.Error(), "")
	case errors.Is(err, runner.ErrTaskRunning), errors.Is(err, runner.ErrShuttingDown):
		writeError(w, http.StatusConflict, "task_running", err.Error(), "")
	case errors.Is(err, runner.ErrTaskDisabled):
		writeError(w, http.StatusConflict, "task_disabled", err.Error(), "")
	case errors.Is(err, runner.ErrSudoDisabled):
		writeError(w, http.StatusForbidden, "sudo_disabled", err.Error(), "")
	case errors.Is(err, runner.ErrSudoRequired):
		writeError(w, http.StatusBadRequest, "sudo_password_required", err.Error(), "sudoPassword")
	case errors.Is(err, runner.ErrSudoUnexpected):
		writeError(w, http.StatusBadRequest, "sudo_password_unexpected", err.Error(), "sudoPassword")
	case errors.Is(err, runner.ErrSudoInvalid):
		writeError(w, http.StatusBadRequest, "sudo_password_invalid", err.Error(), "sudoPassword")
	case errors.Is(err, runner.ErrRunNotRunning):
		writeError(w, http.StatusConflict, "run_not_active", err.Error(), "")
	default:
		s.internalError(w, err)
	}
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "The request could not be completed", "")
}

func writeError(w http.ResponseWriter, status int, code, message, field string) {
	writeJSON(w, status, errorResponse{Error: apiError{Code: code, Message: message, Field: field}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
