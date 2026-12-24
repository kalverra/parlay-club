package reminders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/cloudtasks"
)

// CloudTasksConfig names the queue and the endpoint a task calls.
type CloudTasksConfig struct {
	// Queue is the full path, projects/{project}/locations/{region}/queues/{queue}.
	Queue string
	// BaseURL is the app's public root, without a trailing slash.
	BaseURL string
	// Token is the bearer value POST /internal/reminders expects.
	Token string
}

// CloudTasksOption configures a CloudTasks scheduler, mostly for tests.
type CloudTasksOption func(*cloudTasksOptions)

type cloudTasksOptions struct {
	clientOpts []cloudtasks.Option
}

// WithTasksEndpoint points the scheduler at another Cloud Tasks REST root.
func WithTasksEndpoint(endpoint string) CloudTasksOption {
	return func(o *cloudTasksOptions) {
		o.clientOpts = append(o.clientOpts, cloudtasks.WithTasksEndpoint(endpoint))
	}
}

// WithMetadataURL points the token cache at another metadata endpoint.
func WithMetadataURL(endpoint string) CloudTasksOption {
	return func(o *cloudTasksOptions) {
		o.clientOpts = append(o.clientOpts, cloudtasks.WithMetadataURL(endpoint))
	}
}

// WithHTTPClient replaces the client that calls both endpoints.
func WithHTTPClient(client *http.Client) CloudTasksOption {
	return func(o *cloudTasksOptions) {
		o.clientOpts = append(o.clientOpts, cloudtasks.WithHTTPClient(client))
	}
}

// CloudTasks schedules reminders through the shared Cloud Tasks REST client.
// Sync enforces MaxHorizon, which is Cloud Tasks' own 30-day limit.
type CloudTasks struct {
	client  *cloudtasks.Client
	baseURL string
	token   string
}

// NewCloudTasks builds a scheduler. It rejects a queue path that Google would
// not accept, a base URL that cannot be called, and an empty token, so a
// misconfigured deploy fails at boot instead of at kickoff.
func NewCloudTasks(cfg CloudTasksConfig, opts ...CloudTasksOption) (*CloudTasks, error) {
	queue := strings.Trim(strings.TrimSpace(cfg.Queue), "/")
	if !cloudtasks.ValidQueuePath(queue) {
		return nil, fmt.Errorf(
			"reminders: REMINDER_QUEUE must be projects/{project}/locations/{region}/queues/{queue}, got %q",
			cfg.Queue,
		)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("reminders: BASE_URL must be an http or https URL, got %q", cfg.BaseURL)
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, errors.New("reminders: REMINDER_TOKEN is required to schedule reminders")
	}

	var o cloudTasksOptions
	for _, opt := range opts {
		opt(&o)
	}
	client, err := cloudtasks.New(queue, o.clientOpts...)
	if err != nil {
		return nil, fmt.Errorf("reminders: %w", err)
	}
	return &CloudTasks{
		client:  client,
		baseURL: baseURL,
		token:   token,
	}, nil
}

// Durable reports true: Cloud Tasks holds the task when this process stops.
func (c *CloudTasks) Durable() bool { return true }

// Enqueue creates one named task that POSTs the reminder endpoint at at. A
// duplicate name comes back as a 409, which means the task already exists and
// is not an error.
func (c *CloudTasks) Enqueue(ctx context.Context, slipID int64, start time.Time, leadMinutes int, at time.Time) error {
	if slipID <= 0 {
		return fmt.Errorf("reminders: slip id %d is not positive", slipID)
	}
	if leadMinutes <= 0 {
		return fmt.Errorf("reminders: lead minutes %d is not positive", leadMinutes)
	}

	unix := start.UTC().Unix()
	err := c.client.Enqueue(ctx, cloudtasks.TaskSpec{
		Key:          taskKey(slipID, unix, leadMinutes),
		URL:          c.taskURL(slipID, unix, leadMinutes),
		BearerToken:  c.token,
		ScheduleTime: at,
	})
	if errors.Is(err, cloudtasks.ErrAlreadyExists) {
		return ErrAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("reminders: %w", err)
	}
	return nil
}

// taskKey is deterministic, so Cloud Tasks rejects a second task for the same
// slip, start, and checkpoint with ALREADY_EXISTS.
func taskKey(slipID, startUnix int64, leadMinutes int) string {
	return fmt.Sprintf("slip-%d-%d-%dm", slipID, startUnix, leadMinutes)
}

// taskURL returns the reminder callback URL for one slip start and checkpoint.
func (c *CloudTasks) taskURL(slipID, startUnix int64, leadMinutes int) string {
	return fmt.Sprintf(
		"%s/internal/reminders?slip=%d&start=%d&lead=%d",
		c.baseURL,
		slipID,
		startUnix,
		leadMinutes,
	)
}

// EnqueueResults creates one named results check task for kickoff and attempt.
// A duplicate name comes back as ErrAlreadyExists, so a retried handler cannot
// fork a second chain.
func (c *CloudTasks) EnqueueResults(
	ctx context.Context,
	kickoff time.Time,
	attempt int,
	at time.Time,
) error {
	if err := validateResultsTask(kickoff, attempt); err != nil {
		return err
	}
	key := resultsTaskKey(kickoff, attempt)
	url := fmt.Sprintf(
		"%s/internal/results?kickoff=%d&attempt=%d",
		c.baseURL,
		kickoff.UTC().Unix(),
		attempt,
	)
	err := c.client.Enqueue(ctx, cloudtasks.TaskSpec{
		Key:          key,
		URL:          url,
		BearerToken:  c.token,
		ScheduleTime: at,
	})
	if errors.Is(err, cloudtasks.ErrAlreadyExists) {
		return ErrAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("reminders: %w", err)
	}
	return nil
}
