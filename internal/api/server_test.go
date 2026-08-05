package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"taskpad/internal/domain"
	"taskpad/internal/profile"
	"taskpad/internal/runner"
)

func TestProfileAPIRequiresETag(t *testing.T) {
	t.Parallel()

	server, _ := testServer(t)
	created := requestJSON[profileResource](t, server, http.MethodPost, "/api/v1/profiles", `{"name":"Test","description":""}`, "")

	request := httptest.NewRequest(http.MethodPut, "/api/v1/profiles/"+created.Profile.ID, strings.NewReader(`{"name":"Changed","description":""}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusPreconditionRequired {
		t.Fatalf("PUT status = %d, want %d", response.Code, http.StatusPreconditionRequired)
	}

	request = httptest.NewRequest(http.MethodPut, "/api/v1/profiles/"+created.Profile.ID, strings.NewReader(`{"name":"Changed","description":""}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", created.ETag)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200: %s", response.Code, response.Body.String())
	}
}

func TestDecodeRequestValidatesJSON(t *testing.T) {
	t.Parallel()

	oversized := append([]byte(`{"name":"`), bytes.Repeat([]byte("a"), maxRequestBody)...)
	oversized = append(oversized, '"', '}')
	tests := []struct {
		name        string
		body        []byte
		contentType string
		wantStatus  int
		wantCode    string
	}{
		{name: "requires JSON content type", body: []byte(`{}`), wantStatus: http.StatusUnsupportedMediaType, wantCode: "unsupported_media_type"},
		{name: "rejects unknown field", body: []byte(`{"unknown":true}`), contentType: "application/json", wantStatus: http.StatusBadRequest, wantCode: "invalid_json"},
		{name: "rejects multiple values", body: []byte(`{} {}`), contentType: "application/json", wantStatus: http.StatusBadRequest, wantCode: "invalid_json"},
		{name: "rejects oversized body", body: oversized, contentType: "application/json", wantStatus: http.StatusRequestEntityTooLarge, wantCode: "request_too_large"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request := httptest.NewRequest(http.MethodPost, "/api/test", bytes.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			recorder := httptest.NewRecorder()
			var destination struct {
				Name string `json:"name"`
			}
			if decodeRequest(recorder, request, &destination) {
				t.Fatal("decodeRequest() = true, want false")
			}
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			var response errorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if response.Error.Code != test.wantCode {
				t.Fatalf("error code = %q, want %q", response.Error.Code, test.wantCode)
			}
		})
	}
}

func TestTaskOrderAPI(t *testing.T) {
	t.Parallel()

	server, profiles := testServer(t)
	created := requestJSON[profileResource](t, server, http.MethodPost, "/api/v1/profiles", `{"name":"Test","description":""}`, "")
	first, etag, err := profiles.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name: "First", Command: "true", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, etag, err := profiles.CreateTask(created.Profile.ID, etag, domain.TaskInput{
		Name: "Second", Command: "true", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(domain.TaskOrderInput{TaskIDs: []string{second.ID, first.ID}})
	if err != nil {
		t.Fatal(err)
	}

	reordered := requestJSON[profileResource](
		t,
		server,
		http.MethodPut,
		"/api/v1/profiles/"+created.Profile.ID+"/tasks/order",
		string(body),
		etag,
	)
	if got := []string{reordered.Profile.Tasks[0].ID, reordered.Profile.Tasks[1].ID}; !slices.Equal(got, []string{second.ID, first.ID}) {
		t.Fatalf("reordered task IDs = %v, want [%s %s]", got, second.ID, first.ID)
	}
}

func TestRunAPIRequiresCurrentETag(t *testing.T) {
	t.Parallel()

	server, profiles := testServer(t)
	created, err := profiles.Create(domain.ProfileInput{Name: "Run precondition"})
	if err != nil {
		t.Fatal(err)
	}
	task, etag, err := profiles.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name: "Echo", Command: "true", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/profiles/" + created.Profile.ID + "/tasks/" + task.ID + "/runs"

	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusPreconditionRequired {
		t.Fatalf("missing ETag status = %d, want %d", response.Code, http.StatusPreconditionRequired)
	}

	request = httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"stale"`)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale ETag status = %d, want %d", response.Code, http.StatusPreconditionFailed)
	}

	request = httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", etag)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("current ETag status = %d, want %d: %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if cacheControl := response.Header().Get("Cache-Control"); cacheControl != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cacheControl)
	}
}

func TestRunAPIValidatesAndAcceptsTaskParameters(t *testing.T) {
	t.Parallel()

	server, profiles := testServer(t)
	created, err := profiles.Create(domain.ProfileInput{Name: "Parameters"})
	if err != nil {
		t.Fatal(err)
	}
	task, etag, err := profiles.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name:    "Deploy",
		Command: `test "$CHANNEL" = stable`,
		Parameters: []domain.TaskParameter{
			{Name: "CHANNEL", Required: true},
		},
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/profiles/" + created.Profile.ID + "/tasks/" + task.ID + "/runs"

	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"parameters":{}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", etag)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing parameter status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	var failure errorResponse
	if err := json.NewDecoder(response.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	if failure.Error.Field != "parameters.CHANNEL" {
		t.Fatalf("missing parameter field = %q, want parameters.CHANNEL", failure.Error.Field)
	}

	request = httptest.NewRequest(
		http.MethodPost,
		path,
		strings.NewReader(`{"parameters":{"CHANNEL":"stable"}}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", etag)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("parameterized start status = %d, want %d: %s", response.Code, http.StatusAccepted, response.Body.String())
	}
}

func TestSudoRunAPIAcceptsEphemeralPassword(t *testing.T) {
	t.Parallel()

	profiles, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runs := runner.New(runner.Config{
		MaxHistory:     20,
		MaxLogBytes:    4096,
		AllowSudo:      true,
		SudoExecutable: "taskpad-test-missing-sudo",
	})
	server := New(profiles, runs).Handler()
	created, err := profiles.Create(domain.ProfileInput{Name: "Elevated"})
	if err != nil {
		t.Fatal(err)
	}
	task, etag, err := profiles.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name: "Elevated", Command: "true", RequiresSudo: true, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/profiles/" + created.Profile.ID + "/tasks/" + task.ID + "/runs"

	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", etag)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing sudo password status = %d, want %d", response.Code, http.StatusBadRequest)
	}

	const password = "temporary secret"
	request = httptest.NewRequest(
		http.MethodPost,
		path,
		strings.NewReader(`{"sudoPassword":"`+password+`"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", etag)
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("sudo start status = %d, want %d: %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if strings.Contains(response.Body.String(), password) {
		t.Fatal("sudo password was included in the run response")
	}
	var run domain.Run
	if err := json.NewDecoder(response.Body).Decode(&run); err != nil {
		t.Fatal(err)
	}
	if !run.Task.RequiresSudo {
		t.Fatal("sudo run response did not identify the elevated task")
	}
}

func TestRunEventsSSE(t *testing.T) {
	profiles, runs := testDependencies(t)
	created, err := profiles.Create(domain.ProfileInput{Name: "SSE"})
	if err != nil {
		t.Fatal(err)
	}
	task, etag, err := profiles.CreateTask(created.Profile.ID, created.ETag, domain.TaskInput{
		Name: "Echo", Command: "printf 'hello from taskpad\\n'", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(profiles, runs).Handler())
	defer server.Close()

	startRequest, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/profiles/"+created.Profile.ID+"/tasks/"+task.ID+"/runs",
		bytes.NewReader([]byte("{}")),
	)
	if err != nil {
		t.Fatal(err)
	}
	startRequest.Header.Set("Content-Type", "application/json")
	startRequest.Header.Set("If-Match", etag)
	response, err := http.DefaultClient.Do(startRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("start status = %d", response.StatusCode)
	}
	var run domain.Run
	if err := json.NewDecoder(response.Body).Decode(&run); err != nil {
		t.Fatal(err)
	}

	contextWithTimeout, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(
		contextWithTimeout,
		http.MethodGet,
		server.URL+"/api/v1/runs/"+run.ID+"/events",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if contentType := stream.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", contentType)
	}

	scanner := bufio.NewScanner(stream.Body)
	seenSnapshot := false
	seenLog := false
	seenTerminalStatus := false
	currentEvent := ""
	streamComplete := false
	for scanner.Scan() && !streamComplete {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			currentEvent = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			switch currentEvent {
			case "snapshot":
				seenSnapshot = true
			case "log":
				seenLog = seenLog || strings.Contains(line, "hello from taskpad")
			case "status":
				seenTerminalStatus = strings.Contains(line, `"status":"succeeded"`)
			}
			if seenSnapshot && seenLog && seenTerminalStatus {
				cancel()
				streamComplete = true
			}
		}
	}
	if err := scanner.Err(); err != nil && contextWithTimeout.Err() == nil {
		t.Fatal(err)
	}
	if !seenSnapshot || !seenLog || !seenTerminalStatus {
		t.Fatalf("SSE events: snapshot=%t log=%t terminal=%t", seenSnapshot, seenLog, seenTerminalStatus)
	}
}

func TestWriteSSEEncodesEachMultilineDataLine(t *testing.T) {
	t.Parallel()

	event := domain.Event{
		ID:   7,
		Type: "log",
		Data: json.RawMessage(`{
  "stream": "stderr",
  "text": "persisted output\n"
}`),
	}
	var output bytes.Buffer
	if !writeSSE(&output, event) {
		t.Fatal("writeSSE() failed")
	}
	want := "id: 7\nevent: log\ndata: {\ndata:   \"stream\": \"stderr\",\ndata:   \"text\": \"persisted output\\n\"\ndata: }\n\n"
	if output.String() != want {
		t.Fatalf("writeSSE() = %q, want %q", output.String(), want)
	}
}

func testServer(t *testing.T) (http.Handler, *profile.Store) {
	t.Helper()
	profiles, runs := testDependencies(t)
	return New(profiles, runs).Handler(), profiles
}

func testDependencies(t *testing.T) (*profile.Store, *runner.Runner) {
	t.Helper()
	profiles, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return profiles, runner.New(runner.Config{MaxHistory: 20, MaxLogBytes: 4096})
}

func requestJSON[T any](
	t *testing.T,
	handler http.Handler,
	method string,
	path string,
	body string,
	etag string,
) T {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if etag != "" {
		request.Header.Set("If-Match", etag)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code < 200 || response.Code >= 300 {
		t.Fatalf("%s %s status = %d: %s", method, path, response.Code, response.Body.String())
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}
