package cloudtasks

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testQueue = "projects/parlay/locations/us-central1/queues/parlay-club-tasks"

type tasksRequest struct {
	Task struct {
		Name             string `json:"name"`
		ScheduleTime     string `json:"scheduleTime"`
		DispatchDeadline string `json:"dispatchDeadline"`
		HTTPRequest      struct {
			URL        string            `json:"url"`
			HTTPMethod string            `json:"httpMethod"`
			Headers    map[string]string `json:"headers"`
		} `json:"httpRequest"`
	} `json:"task"`
}

type tasksServer struct {
	*httptest.Server
	status int
	auth   atomic.Value
	path   atomic.Value
	body   atomic.Value
}

func newTasksServer(t *testing.T, status int) *tasksServer {
	t.Helper()

	server := &tasksServer{status: status}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.path.Store(r.URL.Path)
		server.auth.Store(r.Header.Get("Authorization"))
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		server.body.Store(string(raw))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	return server
}

type metadataServer struct {
	*httptest.Server
	calls     atomic.Int64
	status    int
	expiresIn int
	flavor    atomic.Value
}

func newMetadataServer(t *testing.T, status, expiresIn int) *metadataServer {
	t.Helper()

	server := &metadataServer{status: status, expiresIn: expiresIn}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.calls.Add(1)
		server.flavor.Store(r.Header.Get("Metadata-Flavor"))
		if status != http.StatusOK {
			http.Error(w, "metadata is down", status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "meta-token",
			"expires_in":   expiresIn,
			"token_type":   "Bearer",
		})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestEnqueueImmediateTask(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	client, err := New(
		testQueue,
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	err = client.Enqueue(t.Context(), TaskSpec{
		Key:              "refresh-12345",
		URL:              "https://parlay.example.com/internal/refresh",
		BearerToken:      "refresh-secret",
		DispatchDeadline: 3 * time.Minute,
	})
	require.NoError(t, err)

	assert.Equal(t, "/v2/"+testQueue+"/tasks", tasks.path.Load())
	assert.Equal(t, "Bearer meta-token", tasks.auth.Load())
	assert.Equal(t, "Google", metadata.flavor.Load())
	assert.Equal(t, int64(1), metadata.calls.Load())

	rawBody := tasks.body.Load().(string)
	assert.NotContains(t, rawBody, "scheduleTime", "immediate task must omit scheduleTime")

	var sent tasksRequest
	require.NoError(t, json.Unmarshal([]byte(rawBody), &sent))
	assert.Regexp(t, `^`+testQueue+`/tasks/[0-9a-f]{4}-refresh-12345$`, sent.Task.Name)
	assert.Empty(t, sent.Task.ScheduleTime)
	assert.Equal(t, "180s", sent.Task.DispatchDeadline)
	assert.Equal(t, "https://parlay.example.com/internal/refresh", sent.Task.HTTPRequest.URL)
	assert.Equal(t, http.MethodPost, sent.Task.HTTPRequest.HTTPMethod)
	assert.Equal(t, "Bearer refresh-secret", sent.Task.HTTPRequest.Headers["Authorization"])
}

func TestEnqueueScheduledTaskAndReusesToken(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	client, err := New(
		testQueue,
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	at := time.Date(2026, 11, 8, 17, 45, 0, 0, time.UTC)
	require.NoError(t, client.Enqueue(t.Context(), TaskSpec{
		Key:          "slip-42-1794160800-15m",
		URL:          "https://parlay.example.com/internal/reminders?slip=42",
		BearerToken:  "reminder-secret",
		ScheduleTime: at,
	}))

	rawBody := tasks.body.Load().(string)
	assert.NotContains(t, rawBody, "dispatchDeadline", "zero deadline must be omitted")

	var sent tasksRequest
	require.NoError(t, json.Unmarshal([]byte(rawBody), &sent))
	assert.Regexp(t, `^`+testQueue+`/tasks/[0-9a-f]{4}-slip-42-1794160800-15m$`, sent.Task.Name)
	assert.Equal(t, at.Format(time.RFC3339), sent.Task.ScheduleTime)
	assert.Equal(t, "https://parlay.example.com/internal/reminders?slip=42", sent.Task.HTTPRequest.URL)
	assert.Equal(t, http.MethodPost, sent.Task.HTTPRequest.HTTPMethod)
	assert.Equal(t, "Bearer reminder-secret", sent.Task.HTTPRequest.Headers["Authorization"])

	require.NoError(t, client.Enqueue(t.Context(), TaskSpec{
		Key:          "slip-42-1794160800-5m",
		URL:          "https://parlay.example.com/internal/reminders?slip=42",
		ScheduleTime: at.Add(10 * time.Minute),
	}))
	assert.Equal(t, int64(1), metadata.calls.Load(), "cached token serves the second task")
	rawBody = tasks.body.Load().(string)
	assert.NotContains(t, rawBody, "headers", "empty bearer token omits headers")
}

func TestEnqueueTreatsConflictAsAlreadyExists(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusConflict)
	client, err := New(
		testQueue,
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	err = client.Enqueue(t.Context(), TaskSpec{
		Key: "refresh-12345",
		URL: "https://parlay.example.com/internal/refresh",
	})
	require.ErrorIs(t, err, ErrAlreadyExists)
}

func TestEnqueueReportsTaskFailure(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusServiceUnavailable)
	client, err := New(
		testQueue,
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	err = client.Enqueue(t.Context(), TaskSpec{
		Key: "refresh-12345",
		URL: "https://parlay.example.com/internal/refresh",
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrAlreadyExists)
	assert.Contains(t, err.Error(), "status 503")
}

func TestEnqueueFailsWhenMetadataServerFails(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusInternalServerError, 0)
	client, err := New(
		testQueue,
		WithTasksEndpoint("https://tasks.invalid"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	err = client.Enqueue(t.Context(), TaskSpec{
		Key: "refresh-12345",
		URL: "https://parlay.example.com/internal/refresh",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata token")
}

func TestEnqueueRefreshesExpiredToken(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	client, err := New(
		testQueue,
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	base := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	client.tokens.now = func() time.Time { return base }

	require.NoError(t, client.Enqueue(t.Context(), TaskSpec{
		Key: "first",
		URL: "https://parlay.example.com/internal/refresh",
	}))
	assert.Equal(t, int64(1), metadata.calls.Load())

	client.tokens.now = func() time.Time { return base.Add(2 * time.Hour) }
	require.NoError(t, client.Enqueue(t.Context(), TaskSpec{
		Key: "second",
		URL: "https://parlay.example.com/internal/refresh",
	}))
	assert.Equal(t, int64(2), metadata.calls.Load(), "expired token is fetched again")
}

func TestEnqueueValidatesSpec(t *testing.T) {
	t.Parallel()

	client, err := New(testQueue)
	require.NoError(t, err)

	err = client.Enqueue(t.Context(), TaskSpec{Key: "  ", URL: "https://parlay.example.com/internal/refresh"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task key")

	err = client.Enqueue(t.Context(), TaskSpec{Key: "refresh-1", URL: "  "})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task URL")
}

func TestValidQueuePathAndNew(t *testing.T) {
	t.Parallel()

	assert.True(t, ValidQueuePath(testQueue))
	assert.False(t, ValidQueuePath("parlay-club-tasks"))
	assert.False(t, ValidQueuePath("projects//locations/us-central1/queues/q"))
	assert.False(t, ValidQueuePath("projects/p/locations/r/queues/"))
	assert.False(t, ValidQueuePath("projects/p/zones/r/queues/q"))

	_, err := New("bad-queue")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "projects/{project}/locations/{region}/queues/{queue}")
}

func TestTaskNamesAreStableAndPrefixed(t *testing.T) {
	t.Parallel()

	client, err := New(testQueue)
	require.NoError(t, err)

	first := client.taskName("slip-42-1794160800-15m")
	assert.Equal(t, first, client.taskName("slip-42-1794160800-15m"))
	assert.NotEqual(t, first, client.taskName("slip-42-1794160800-5m"))
	name := strings.TrimPrefix(first, testQueue+"/tasks/")
	assert.Len(t, name, len("0000-slip-42-1794160800-15m"))
}

func TestWithHTTPClientReplacesBothClients(t *testing.T) {
	t.Parallel()

	custom := &http.Client{Timeout: 2 * time.Second}
	client, err := New(testQueue, WithHTTPClient(custom))
	require.NoError(t, err)
	assert.Same(t, custom, client.client)
	assert.Same(t, custom, client.tokens.client)
}

func TestFormatProtobufDuration(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "180s", formatProtobufDuration(3*time.Minute))
	assert.Equal(t, "1.5s", formatProtobufDuration(1500*time.Millisecond))
}
