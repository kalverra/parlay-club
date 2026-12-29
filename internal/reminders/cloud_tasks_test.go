package reminders

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testQueue is the queue path the Cloud Tasks tests enqueue against.
const testQueue = "projects/parlay/locations/us-central1/queues/parlay-club-reminders"

// tasksRequest mirrors the tasks.create body for assertions.
type tasksRequest struct {
	Task struct {
		Name         string `json:"name"`
		ScheduleTime string `json:"scheduleTime"`
		HTTPRequest  struct {
			URL        string            `json:"url"`
			HTTPMethod string            `json:"httpMethod"`
			Headers    map[string]string `json:"headers"`
		} `json:"httpRequest"`
	} `json:"task"`
}

// tasksServer stands in for the Cloud Tasks API and records one request.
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

// metadataServer stands in for the metadata token endpoint and counts calls.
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

func TestCloudTasksEnqueuesANamedTask(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{
			Queue:   testQueue,
			BaseURL: "https://parlay.example.com",
			Token:   "reminder-secret",
		},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	at := start.Add(-15 * time.Minute)
	require.NoError(t, scheduler.Enqueue(t.Context(), 42, start, 15, at))

	assert.Equal(t, "/v2/"+testQueue+"/tasks", tasks.path.Load())
	assert.Equal(t, "Bearer meta-token", tasks.auth.Load())
	assert.Equal(t, "Google", metadata.flavor.Load())
	assert.Equal(t, int64(1), metadata.calls.Load())

	var sent tasksRequest
	require.NoError(t, json.Unmarshal([]byte(tasks.body.Load().(string)), &sent))
	assert.Regexp(
		t,
		`^`+testQueue+`/tasks/[0-9a-f]{4}-slip-42-`+strconv.FormatInt(start.Unix(), 10)+`-15m$`,
		sent.Task.Name,
	)
	assert.Equal(t, at.UTC().Format(time.RFC3339), sent.Task.ScheduleTime)
	assert.Equal(
		t,
		"https://parlay.example.com/internal/reminders?slip=42&start="+strconv.FormatInt(start.Unix(), 10)+"&lead=15",
		sent.Task.HTTPRequest.URL,
	)
	assert.Equal(t, http.MethodPost, sent.Task.HTTPRequest.HTTPMethod)
	assert.Equal(t, "Bearer reminder-secret", sent.Task.HTTPRequest.Headers["Authorization"])

	require.NoError(t, scheduler.Enqueue(t.Context(), 42, start, 5, start.Add(-5*time.Minute)))
	assert.Equal(t, int64(1), metadata.calls.Load(), "the cached token serves the second task")
	require.NoError(t, json.Unmarshal([]byte(tasks.body.Load().(string)), &sent))
	assert.Regexp(
		t,
		`^`+testQueue+`/tasks/[0-9a-f]{4}-slip-42-`+strconv.FormatInt(start.Unix(), 10)+`-5m$`,
		sent.Task.Name,
	)
	assert.Equal(
		t,
		"https://parlay.example.com/internal/reminders?slip=42&start="+strconv.FormatInt(start.Unix(), 10)+"&lead=5",
		sent.Task.HTTPRequest.URL,
	)
}

func TestCloudTasksEnqueuesAResultsCheck(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{
			Queue:   testQueue,
			BaseURL: "https://parlay.example.com",
			Token:   "reminder-secret",
		},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	at := kickoff.Add(3*time.Hour + 15*time.Minute)
	require.NoError(t, scheduler.EnqueueResults(t.Context(), kickoff, 2, at))

	var sent tasksRequest
	require.NoError(t, json.Unmarshal([]byte(tasks.body.Load().(string)), &sent))
	kickoffUnix := strconv.FormatInt(kickoff.Unix(), 10)
	assert.Regexp(
		t,
		`^`+testQueue+`/tasks/[0-9a-f]{4}-results-`+kickoffUnix+`-2$`,
		sent.Task.Name,
	)
	assert.Equal(t, at.UTC().Format(time.RFC3339), sent.Task.ScheduleTime)
	assert.Equal(
		t,
		"https://parlay.example.com/internal/results?kickoff="+kickoffUnix+"&attempt=2",
		sent.Task.HTTPRequest.URL,
	)
	assert.Equal(t, http.MethodPost, sent.Task.HTTPRequest.HTTPMethod)
	assert.Equal(t, "Bearer reminder-secret", sent.Task.HTTPRequest.Headers["Authorization"])

	for _, attempt := range []int{0, 9} {
		err = scheduler.EnqueueResults(t.Context(), kickoff, attempt, at)
		require.ErrorIs(t, err, ErrBadResultsTask)
		assert.Contains(t, err.Error(), "attempt")
	}
	require.ErrorIs(t, scheduler.EnqueueResults(t.Context(), time.Time{}, 1, at), ErrBadResultsTask)
}

func TestCloudTasksTreatsConflictAsAlreadyExists(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusConflict)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{Queue: testQueue, BaseURL: "https://parlay.example.com", Token: "secret"},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	err = scheduler.Enqueue(t.Context(), 42, start, 15, start.Add(-15*time.Minute))
	require.ErrorIs(t, err, ErrAlreadyExists)

	err = scheduler.EnqueueResults(t.Context(), start, 1, start.Add(3*time.Hour))
	require.ErrorIs(t, err, ErrAlreadyExists)
}

func TestCloudTasksReportsATaskFailure(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusServiceUnavailable)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{Queue: testQueue, BaseURL: "https://parlay.example.com", Token: "secret"},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	err = scheduler.Enqueue(t.Context(), 42, start, 15, start.Add(-15*time.Minute))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrAlreadyExists)
	require.Contains(t, err.Error(), "status 503")
}

func TestCloudTasksFailsWhenTheMetadataServerDoes(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusInternalServerError, 0)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{Queue: testQueue, BaseURL: "https://parlay.example.com", Token: "secret"},
		WithTasksEndpoint("https://tasks.invalid"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	err = scheduler.Enqueue(t.Context(), 42, start, 15, start.Add(-15*time.Minute))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata token")
}

func TestCloudTasksRefreshesAnExpiredToken(t *testing.T) {
	t.Parallel()

	// expiresIn below the 1-minute refresh margin forces a fetch on the next call.
	metadata := newMetadataServer(t, http.StatusOK, 30)
	tasks := newTasksServer(t, http.StatusOK)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{Queue: testQueue, BaseURL: "https://parlay.example.com", Token: "secret"},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	require.NoError(t, scheduler.Enqueue(t.Context(), 42, start, 15, start.Add(-15*time.Minute)))
	assert.Equal(t, int64(1), metadata.calls.Load())

	require.NoError(t, scheduler.Enqueue(t.Context(), 42, start, 5, start.Add(-5*time.Minute)))
	assert.Equal(t, int64(2), metadata.calls.Load(), "an expiring token is fetched again")
}

func TestCloudTasksRejectsBadConfig(t *testing.T) {
	t.Parallel()

	valid := CloudTasksConfig{Queue: testQueue, BaseURL: "https://parlay.example.com", Token: "secret"}

	tests := map[string]struct {
		cfg  CloudTasksConfig
		want string
	}{
		"short queue path": {
			cfg:  CloudTasksConfig{Queue: "parlay-club-reminders", BaseURL: valid.BaseURL, Token: valid.Token},
			want: "REMINDER_QUEUE",
		},
		"queue with a blank part": {
			cfg: CloudTasksConfig{
				Queue:   "projects//locations/us-central1/queues/q",
				BaseURL: valid.BaseURL,
				Token:   valid.Token,
			},
			want: "REMINDER_QUEUE",
		},
		"bare base url": {
			cfg:  CloudTasksConfig{Queue: valid.Queue, BaseURL: "parlay.example.com", Token: valid.Token},
			want: "BASE_URL",
		},
		"empty token": {
			cfg:  CloudTasksConfig{Queue: valid.Queue, BaseURL: valid.BaseURL, Token: "  "},
			want: "REMINDER_TOKEN",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := NewCloudTasks(test.cfg)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
}

func TestCloudTasksTaskNamesAreStable(t *testing.T) {
	t.Parallel()

	metadata := newMetadataServer(t, http.StatusOK, 3599)
	tasks := newTasksServer(t, http.StatusOK)
	scheduler, err := NewCloudTasks(
		CloudTasksConfig{
			Queue:   testQueue,
			BaseURL: "https://parlay.example.com",
			Token:   "secret",
		},
		WithTasksEndpoint(tasks.URL+"/v2"),
		WithMetadataURL(metadata.URL),
	)
	require.NoError(t, err)

	start := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	enqueueName := func(slipID int64, s time.Time, lead int) string {
		t.Helper()
		require.NoError(t, scheduler.Enqueue(t.Context(), slipID, s, lead, s.Add(-time.Duration(lead)*time.Minute)))
		var sent tasksRequest
		require.NoError(t, json.Unmarshal([]byte(tasks.body.Load().(string)), &sent))
		return sent.Task.Name
	}

	first := enqueueName(42, start, 15)
	assert.Equal(t, first, enqueueName(42, start, 15))
	assert.NotEqual(t, first, enqueueName(42, start, 5))
	assert.NotEqual(t, first, enqueueName(43, start, 15))
	assert.NotEqual(t, first, enqueueName(42, start.Add(time.Hour), 15))
	name := strings.TrimPrefix(first, testQueue+"/tasks/")
	assert.Len(t, name, len("0000-slip-42-")+len(strconv.FormatInt(start.Unix(), 10))+len("-15m"))

	err = scheduler.Enqueue(t.Context(), 42, start, 0, start)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lead minutes")
}
