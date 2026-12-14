// Package lease provides a GCS-backed distributed writer lease using object
// generation preconditions (CAS) so at most one Cloud Run instance can
// replicate to a Litestream GCS prefix at a time.
package lease

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultTTL is how long a writer lease stays valid without renewal.
	DefaultTTL = 45 * time.Second
	// DefaultRenewInterval is how often the active writer renews its lease.
	DefaultRenewInterval = 15 * time.Second
	// DefaultAcquireWait is how long a booting instance waits for a shutting-down
	// predecessor before failing startup.
	DefaultAcquireWait = 50 * time.Second
	// DefaultPollInterval is the delay between acquire retries while waiting.
	DefaultPollInterval = 2 * time.Second
	// DefaultDrainPollInterval is how often the active writer polls for drain requests.
	DefaultDrainPollInterval = 3 * time.Second

	gcsDefaultBaseURL = "https://storage.googleapis.com"
	metadataTokenURL  = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"
)

var (
	// ErrLeaseHeld indicates another instance currently holds an unexpired lease.
	ErrLeaseHeld = errors.New("writer lease held by another instance")
	// ErrLeaseLost indicates the instance's lease generation is no longer current.
	ErrLeaseLost = errors.New("writer lease lost")
)

// Record is the JSON payload stored in the GCS lock object.
type Record struct {
	Holder    string    `json:"holder"`
	ExpiresAt time.Time `json:"expires_at"`
}

// State tracks an acquired lease, including its GCS object generation.
type State struct {
	Holder     string    `json:"holder"`
	ExpiresAt  time.Time `json:"expires_at"`
	Generation int64     `json:"generation"`
}

// Store abstracts CAS operations on a single lock object.
type Store interface {
	Read(ctx context.Context) (Record, int64, bool, error)
	Write(ctx context.Context, rec Record, ifGenMatch int64) (int64, error)
	Delete(ctx context.Context, ifGenMatch int64) error
}

// DrainStore is an optional Store capability for signaling a running writer to
// shut down gracefully (for example, during a deploy while long-lived SSE
// streams are open).
type DrainStore interface {
	ConsumeDrain(ctx context.Context) (bool, error)
	ClearDrain(ctx context.Context) error
}

// GCSStore implements Store against the GCS JSON API using ifGenerationMatch.
type GCSStore struct {
	client  *http.Client
	baseURL string
	bucket  string
	object  string
}

// NewGCSStore constructs a GCSStore against a specific baseURL (e.g. an httptest server).
func NewGCSStore(client *http.Client, baseURL, bucket, object string) *GCSStore {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	if baseURL == "" {
		baseURL = gcsDefaultBaseURL
	}
	return &GCSStore{
		client:  client,
		baseURL: strings.TrimRight(baseURL, "/"),
		bucket:  bucket,
		object:  object,
	}
}

// DefaultGCSClient returns an HTTP client authenticated via the GCE/Cloud Run
// metadata server.
func DefaultGCSClient(_ context.Context) (*http.Client, error) {
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: &metadataTokenTransport{base: http.DefaultTransport},
	}, nil
}

type metadataTokenTransport struct {
	base   http.RoundTripper
	mu     sync.Mutex
	token  string
	expiry time.Time
}

func (t *metadataTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := t.getToken(req.Context())
	if err != nil {
		return nil, err
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+tok)
	return t.base.RoundTrip(clone)
}

func (t *metadataTokenTransport) getToken(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && time.Now().Before(t.expiry) {
		return t.token, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataTokenURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	c := &http.Client{Timeout: 3 * time.Second, Transport: t.base}
	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("metadata token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("metadata token status %s", resp.Status)
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("decode metadata token: %w", err)
	}
	t.token = payload.AccessToken
	ttl := max(time.Duration(payload.ExpiresIn)*time.Second-30*time.Second, 10*time.Second)
	t.expiry = time.Now().Add(ttl)
	return t.token, nil
}

// ParseGCSReplicaURL extracts the bucket and lock object path from a gs:// replica URL.
func ParseGCSReplicaURL(raw string) (bucket, object string, err error) {
	if !strings.HasPrefix(raw, "gs://") {
		return "", "", fmt.Errorf("replica URL %q is not a gs:// URL", raw)
	}
	rest := strings.TrimPrefix(raw, "gs://")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		return "", "", fmt.Errorf("replica URL %q missing bucket", raw)
	}
	parts := strings.SplitN(rest, "/", 2)
	bucket = parts[0]
	if len(parts) == 1 || parts[1] == "" {
		return bucket, "writer.lock", nil
	}
	return bucket, strings.TrimRight(parts[1], "/") + "/writer.lock", nil
}

func (s *GCSStore) Read(ctx context.Context) (Record, int64, bool, error) {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s?alt=media",
		s.baseURL, url.PathEscape(s.bucket), url.PathEscape(s.object))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Record{}, 0, false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return Record{}, 0, false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return Record{}, 0, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return Record{}, 0, false, fmt.Errorf("gcs read %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var rec Record
	if err := json.NewDecoder(resp.Body).Decode(&rec); err != nil {
		return Record{}, 0, false, fmt.Errorf("decode lease record: %w", err)
	}
	genStr := resp.Header.Get("X-Goog-Generation")
	gen, err := strconv.ParseInt(genStr, 10, 64)
	if err != nil || gen <= 0 {
		// Fall back to metadata endpoint if X-Goog-Generation header is absent.
		gen, err = s.readGeneration(ctx)
		if err != nil {
			return Record{}, 0, false, err
		}
	}
	return rec, gen, true, nil
}

func (s *GCSStore) readGeneration(ctx context.Context) (int64, error) {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s",
		s.baseURL, url.PathEscape(s.bucket), url.PathEscape(s.object))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("gcs metadata %s", resp.Status)
	}
	var meta struct {
		Generation string `json:"generation"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return 0, err
	}
	return strconv.ParseInt(meta.Generation, 10, 64)
}

var errPreconditionFailed = errors.New("precondition failed")

func (s *GCSStore) Write(ctx context.Context, rec Record, ifGenMatch int64) (int64, error) {
	payload, err := json.Marshal(rec)
	if err != nil {
		return 0, err
	}
	u := fmt.Sprintf("%s/upload/storage/v1/b/%s/o?uploadType=media&name=%s&ifGenerationMatch=%d",
		s.baseURL, url.PathEscape(s.bucket), url.QueryEscape(s.object), ifGenMatch)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusPreconditionFailed || resp.StatusCode == http.StatusNotFound {
		return 0, errPreconditionFailed
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return 0, fmt.Errorf("gcs write %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var meta struct {
		Generation string `json:"generation"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return 0, err
	}
	gen, err := strconv.ParseInt(meta.Generation, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse generation %q: %w", meta.Generation, err)
	}
	return gen, nil
}

// Delete removes the lock object only if its generation matches ifGenMatch.
func (s *GCSStore) Delete(ctx context.Context, ifGenMatch int64) error {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s?ifGenerationMatch=%d",
		s.baseURL, url.PathEscape(s.bucket), url.PathEscape(s.object), ifGenMatch)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusPreconditionFailed ||
		resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("gcs delete %s: %s", resp.Status, strings.TrimSpace(string(body)))
}

func (s *GCSStore) drainObject() string {
	dir := path.Dir(s.object)
	if dir == "." || dir == "/" {
		return "drain.req"
	}
	return dir + "/drain.req"
}

// ConsumeDrain checks whether a drain request object exists alongside the
// writer lock. If present, it deletes the object and returns true.
func (s *GCSStore) ConsumeDrain(ctx context.Context) (bool, error) {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s",
		s.baseURL, url.PathEscape(s.bucket), url.PathEscape(s.drainObject()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return false, fmt.Errorf("gcs drain check %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	_ = s.ClearDrain(ctx)
	return true, nil
}

// ClearDrain removes any stale drain request object alongside the writer lock.
func (s *GCSStore) ClearDrain(ctx context.Context) error {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s",
		s.baseURL, url.PathEscape(s.bucket), url.PathEscape(s.drainObject()))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent ||
		resp.StatusCode == http.StatusOK {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("gcs drain delete %s: %s", resp.Status, strings.TrimSpace(string(body)))
}

// Manager acquires, renews, and releases a writer lease.
type Manager struct {
	store  Store
	holder string
	ttl    time.Duration
	Now    func() time.Time
	// OnWait, if set, is called when Acquire begins waiting on another holder
	// (once per holder change).
	OnWait func(Record)
}

// NewManager creates a Manager for a single instance identity.
func NewManager(store Store, holder string, ttl time.Duration) *Manager {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Manager{
		store:  store,
		holder: holder,
		ttl:    ttl,
		Now:    time.Now,
	}
}

// Acquire tries to acquire the writer lease, waiting up to waitTimeout if
// another holder currently owns an unexpired lease.
func (m *Manager) Acquire(ctx context.Context, waitTimeout, pollInterval time.Duration) (State, error) {
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	deadline := time.Now().Add(waitTimeout)
	var (
		last               Record
		hasLast            bool
		lastNotifiedHolder string
		hasNotified        bool
	)

	for {
		rec, gen, exists, err := m.store.Read(ctx)
		if err != nil {
			return State{}, err
		}

		now := m.Now()
		if !exists || !rec.ExpiresAt.After(now) || rec.Holder == m.holder {
			matchGen := int64(0)
			if exists {
				matchGen = gen
			}
			next := Record{
				Holder:    m.holder,
				ExpiresAt: now.Add(m.ttl),
			}
			newGen, err := m.store.Write(ctx, next, matchGen)
			if err == nil {
				return State{
					Holder:     next.Holder,
					ExpiresAt:  next.ExpiresAt,
					Generation: newGen,
				}, nil
			}
			if !errors.Is(err, errPreconditionFailed) {
				return State{}, err
			}
		} else {
			last = rec
			hasLast = true
			if m.OnWait != nil && (!hasNotified || rec.Holder != lastNotifiedHolder) {
				m.OnWait(rec)
				lastNotifiedHolder = rec.Holder
				hasNotified = true
			}
		}

		if time.Now().After(deadline) {
			if hasLast {
				return State{}, fmt.Errorf(
					"%w (holder=%s expires_at=%s)",
					ErrLeaseHeld,
					last.Holder,
					last.ExpiresAt.UTC().Format(time.RFC3339),
				)
			}
			return State{}, ErrLeaseHeld
		}

		select {
		case <-ctx.Done():
			return State{}, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

// Renew extends the lease TTL if our generation still matches.
func (m *Manager) Renew(ctx context.Context, current State) (State, error) {
	next := Record{
		Holder:    m.holder,
		ExpiresAt: m.Now().Add(m.ttl),
	}
	newGen, err := m.store.Write(ctx, next, current.Generation)
	if errors.Is(err, errPreconditionFailed) {
		return State{}, ErrLeaseLost
	}
	if err != nil {
		return State{}, err
	}
	return State{
		Holder:     next.Holder,
		ExpiresAt:  next.ExpiresAt,
		Generation: newGen,
	}, nil
}

// Release deletes the lock object only if our generation still matches.
func (m *Manager) Release(ctx context.Context, current State) error {
	return m.store.Delete(ctx, current.Generation)
}

// ConsumeDrain reports whether a graceful drain has been requested and clears
// the signal if so.
func (m *Manager) ConsumeDrain(ctx context.Context) (bool, error) {
	ds, ok := m.store.(DrainStore)
	if !ok {
		return false, nil
	}
	return ds.ConsumeDrain(ctx)
}

// ClearDrain removes any stale drain request signal.
func (m *Manager) ClearDrain(ctx context.Context) error {
	ds, ok := m.store.(DrainStore)
	if !ok {
		return nil
	}
	return ds.ClearDrain(ctx)
}

// SaveState writes lease state atomically to a local file for handoff between
// entrypoint acquire/release and the running server.
func SaveState(path string, st State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadState reads lease state from a local file.
func LoadState(path string) (State, error) {
	//nolint:gosec // path is derived from local DB_PATH config, not user input.
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, err
	}
	return st, nil
}

// Watcher keeps a lease renewed in the background and on request activity,
// invoking onLost if another instance takes over the lease.
type Watcher struct {
	mgr               *Manager
	statePath         string
	renewInterval     time.Duration
	drainPollInterval time.Duration
	onLost            func(error)
	onDrain           func()

	mu          sync.Mutex
	state       State
	lastRenewed time.Time
	renewing    bool
}

// NewWatcher wraps an acquired State for periodic and request-driven renewal.
func NewWatcher(
	mgr *Manager,
	statePath string,
	initial State,
	renewInterval time.Duration,
	onLost func(error),
) *Watcher {
	if renewInterval <= 0 {
		renewInterval = DefaultRenewInterval
	}
	return &Watcher{
		mgr:               mgr,
		statePath:         statePath,
		renewInterval:     renewInterval,
		drainPollInterval: DefaultDrainPollInterval,
		onLost:            onLost,
		state:             initial,
		lastRenewed:       time.Now(),
	}
}

// EnsureFresh renews the lease if renewInterval has elapsed since the last renewal.
// Safe for concurrent HTTP handlers; coalesces concurrent checks.
func (w *Watcher) EnsureFresh(ctx context.Context) error {
	w.mu.Lock()
	if w.renewing || time.Since(w.lastRenewed) < w.renewInterval {
		w.mu.Unlock()
		return nil
	}
	w.renewing = true
	st := w.state
	w.mu.Unlock()

	next, err := w.mgr.Renew(ctx, st)

	w.mu.Lock()
	w.renewing = false
	if err == nil {
		w.state = next
		w.lastRenewed = time.Now()
		_ = SaveState(w.statePath, next)
	}
	w.mu.Unlock()

	if errors.Is(err, ErrLeaseLost) && w.onLost != nil {
		w.onLost(err)
	}
	return err
}

// SetOnDrain registers a callback invoked when a graceful drain is requested.
func (w *Watcher) SetOnDrain(fn func()) {
	w.mu.Lock()
	w.onDrain = fn
	w.mu.Unlock()
}

// SetDrainPollInterval overrides how often Run polls for drain signals.
// Non-positive values are ignored.
func (w *Watcher) SetDrainPollInterval(d time.Duration) {
	if d <= 0 {
		return
	}
	w.mu.Lock()
	w.drainPollInterval = d
	w.mu.Unlock()
}

// Run renews the lease periodically and polls for drain requests until ctx is canceled.
func (w *Watcher) Run(ctx context.Context) {
	w.mu.Lock()
	drainInterval := w.drainPollInterval
	w.mu.Unlock()
	if drainInterval <= 0 {
		drainInterval = DefaultDrainPollInterval
	}

	renewTicker := time.NewTicker(w.renewInterval)
	defer renewTicker.Stop()
	drainTicker := time.NewTicker(drainInterval)
	defer drainTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-renewTicker.C:
			_ = w.EnsureFresh(ctx)
		case <-drainTicker.C:
			w.mu.Lock()
			onDrain := w.onDrain
			w.mu.Unlock()
			if onDrain != nil {
				if drained, err := w.mgr.ConsumeDrain(ctx); err == nil && drained {
					onDrain()
					return
				}
			}
		}
	}
}
