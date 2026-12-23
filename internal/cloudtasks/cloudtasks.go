// Package cloudtasks enqueues HTTP tasks through the Cloud Tasks v2 REST API
// using the GCE metadata server for service-account bearer tokens.
package cloudtasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// defaultTasksEndpoint is the Cloud Tasks REST root.
	defaultTasksEndpoint = "https://cloudtasks.googleapis.com/v2"
	// defaultMetadataURL is the runtime service account's token endpoint.
	defaultMetadataURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"
	// metadataFlavor is the header the metadata server requires.
	metadataFlavor = "Google"
	// tokenRefreshMargin refreshes a token this long before it expires.
	tokenRefreshMargin = time.Minute
	// taskNameHashLen is how many hex characters prefix a task name.
	taskNameHashLen = 4
	// defaultTimeout bounds one enqueue, token fetch included.
	defaultTimeout = 10 * time.Second
	// maxBodyBytes caps how much of a response is read.
	maxBodyBytes = 2048
)

// ErrAlreadyExists reports that the queue already holds a task with the same
// deterministic name (HTTP 409 Conflict).
var ErrAlreadyExists = errors.New("cloudtasks: task already exists")

// Option configures a Client, mostly for tests.
type Option func(*Client)

// WithTasksEndpoint points the client at another Cloud Tasks REST root.
func WithTasksEndpoint(endpoint string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(endpoint), "/"); trimmed != "" {
			c.tasksURL = trimmed + "/" + c.queue + "/tasks"
		}
	}
}

// WithMetadataURL points the token cache at another metadata endpoint.
func WithMetadataURL(endpoint string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimSpace(endpoint); trimmed != "" {
			c.tokens.url = trimmed
		}
	}
}

// WithHTTPClient replaces the client that calls both endpoints.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.client = client
			c.tokens.client = client
		}
	}
}

// TaskSpec describes one HTTP task to enqueue in Cloud Tasks.
type TaskSpec struct {
	// Key identifies the task within the queue. Client hashes it into a
	// deterministic name so duplicate creates return ErrAlreadyExists.
	Key string
	// URL is the full HTTP or HTTPS endpoint Cloud Tasks will POST to.
	URL string
	// BearerToken is sent as the Authorization bearer header when non-empty.
	BearerToken string
	// ScheduleTime schedules the task for future delivery. When zero, the field
	// is omitted so Cloud Tasks dispatches immediately.
	ScheduleTime time.Time
	// DispatchDeadline bounds how long Cloud Tasks waits for the HTTP handler.
	// When zero, the field is omitted and Cloud Tasks uses its default.
	DispatchDeadline time.Duration
}

// Client enqueues HTTP tasks through the Cloud Tasks REST API. It needs no
// client library: one JSON POST creates the task, and the runtime service
// account's token comes from the metadata server and is cached until it nears
// expiry.
type Client struct {
	queue    string
	tasksURL string
	client   *http.Client
	tokens   *metadataTokenCache
}

// New builds a Cloud Tasks client for queue. It rejects a queue path that
// Google's API would not accept.
func New(queue string, opts ...Option) (*Client, error) {
	trimmed := strings.Trim(strings.TrimSpace(queue), "/")
	if !ValidQueuePath(trimmed) {
		return nil, fmt.Errorf(
			"cloudtasks: queue must be projects/{project}/locations/{region}/queues/{queue}, got %q",
			queue,
		)
	}

	httpClient := &http.Client{Timeout: defaultTimeout}
	c := &Client{
		queue:    trimmed,
		tasksURL: defaultTasksEndpoint + "/" + trimmed + "/tasks",
		client:   httpClient,
		tokens:   &metadataTokenCache{url: defaultMetadataURL, client: httpClient, now: time.Now},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// Enqueue creates one named HTTP POST task. A duplicate task name comes back
// as HTTP 409, which Enqueue returns as ErrAlreadyExists.
func (c *Client) Enqueue(ctx context.Context, spec TaskSpec) error {
	spec.Key = strings.TrimSpace(spec.Key)
	if spec.Key == "" {
		return errors.New("cloudtasks: task key is required")
	}
	spec.URL = strings.TrimSpace(spec.URL)
	if spec.URL == "" {
		return errors.New("cloudtasks: task URL is required")
	}

	token, err := c.tokens.get(ctx)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(c.task(spec))
	if err != nil {
		return fmt.Errorf("marshal cloud task: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tasksURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build cloud task request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("create cloud task: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusConflict {
		return ErrAlreadyExists
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		return fmt.Errorf(
			"create cloud task: status %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}
	return nil
}

// cloudTask is the tasks.create request body.
type cloudTask struct {
	Task taskPayload `json:"task"`
}

// taskPayload is the task itself: a stable name, optional schedule and
// deadline, and the HTTP target.
type taskPayload struct {
	Name             string      `json:"name"`
	ScheduleTime     string      `json:"scheduleTime,omitempty"`
	DispatchDeadline string      `json:"dispatchDeadline,omitempty"`
	HTTPRequest      taskRequest `json:"httpRequest"`
}

// taskRequest is the HTTP target Cloud Tasks calls.
type taskRequest struct {
	URL        string            `json:"url"`
	HTTPMethod string            `json:"httpMethod"`
	Headers    map[string]string `json:"headers,omitempty"`
}

// task builds the tasks.create request body for spec.
func (c *Client) task(spec TaskSpec) cloudTask {
	payload := taskPayload{
		Name: c.taskName(spec.Key),
		HTTPRequest: taskRequest{
			URL:        spec.URL,
			HTTPMethod: http.MethodPost,
		},
	}
	if !spec.ScheduleTime.IsZero() {
		payload.ScheduleTime = spec.ScheduleTime.UTC().Format(time.RFC3339)
	}
	if spec.DispatchDeadline > 0 {
		payload.DispatchDeadline = formatProtobufDuration(spec.DispatchDeadline)
	}
	if spec.BearerToken != "" {
		payload.HTTPRequest.Headers = map[string]string{"Authorization": "Bearer " + spec.BearerToken}
	}
	return cloudTask{Task: payload}
}

// formatProtobufDuration formats d as a protobuf JSON Duration string (e.g. "180s").
func formatProtobufDuration(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64) + "s"
}

// taskName is deterministic, so Cloud Tasks rejects a duplicate key with
// ALREADY_EXISTS. The short hash prefix spreads names across keyspace, as Cloud
// Tasks recommends for named tasks.
func (c *Client) taskName(key string) string {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))
	prefix := fmt.Sprintf("%0*x", taskNameHashLen, hash.Sum32()&0xffff)
	return c.queue + "/tasks/" + prefix + "-" + key
}

// ValidQueuePath requires the full resource name Google's API expects:
// projects/{project}/locations/{region}/queues/{queue}.
func ValidQueuePath(queue string) bool {
	parts := strings.Split(queue, "/")
	if len(parts) != 6 {
		return false
	}
	if parts[0] != "projects" || parts[2] != "locations" || parts[4] != "queues" {
		return false
	}
	return parts[1] != "" && parts[3] != "" && parts[5] != ""
}

// metadataTokenCache holds the service account token between enqueues. The
// metadata server issues tokens for about an hour, so fetching one per task
// would be wasteful on a burst of enqueues.
type metadataTokenCache struct {
	mu     sync.Mutex
	url    string
	client *http.Client
	now    func() time.Time

	token  string
	expiry time.Time
}

// get returns a cached token, or fetches a new one when the cached token is
// missing or about to expire.
func (t *metadataTokenCache) get(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	if t.token != "" && now.Add(tokenRefreshMargin).Before(t.expiry) {
		return t.token, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url, nil)
	if err != nil {
		return "", fmt.Errorf("build metadata token request: %w", err)
	}
	req.Header.Set("Metadata-Flavor", metadataFlavor)
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch metadata token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return "", fmt.Errorf("read metadata token: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf(
			"metadata token: status %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}

	var doc struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("decode metadata token: %w", err)
	}
	if doc.AccessToken == "" {
		return "", errors.New("metadata token: empty access token")
	}

	ttl := time.Duration(doc.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Minute
	}
	t.token = doc.AccessToken
	t.expiry = now.Add(ttl)
	return t.token, nil
}
