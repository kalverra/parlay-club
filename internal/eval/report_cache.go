package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/lease"
)

const (
	defaultReportTTL                = 15 * time.Minute
	defaultReportErrorBackoff       = 30 * time.Second
	defaultGCSReportTimeout         = 5 * time.Second
	gcsReportDefaultBaseURL         = "https://storage.googleapis.com"
	maxReportObjectBytes      int64 = 32 << 20
	reportFetchKey                  = "market-eval-report"
)

// SnapshotPayload is the serialized artifact written by cmd/eval and read by
// ReportCache from GCS or a local file.
type SnapshotPayload struct {
	Version    string    `json:"version"`
	ComputedAt time.Time `json:"computed_at"`
	Report     Report    `json:"report"`
}

func (p *SnapshotPayload) snapshot() (*Snapshot, bool) {
	if p.Version != SnapshotVersion {
		return nil, false
	}
	return &Snapshot{
		Report:     p.Report,
		Version:    p.Version,
		ComputedAt: p.ComputedAt,
	}, true
}

func decodeSnapshotPayload(data []byte) (*Snapshot, bool) {
	var payload SnapshotPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, false
	}
	return payload.snapshot()
}

// ReportSource fetches the latest version-matched market-wide report. The
// cache passes the key it currently holds so sources can report an unchanged
// object without downloading the payload again.
type ReportSource interface {
	Load(ctx context.Context, currentKey string) (snap *Snapshot, key string, unchanged bool, err error)
}

// ReportCache serves the market-wide evaluation report from memory and
// revalidates it against a ReportSource after TTL expiry.
type ReportCache struct {
	source ReportSource

	// TTL is how long a loaded or cleanly missing report is trusted before
	// revalidating with the source. Zero uses the default 15 minutes.
	TTL time.Duration
	// ErrorBackoff is how long a failed source load is remembered before
	// retrying. Zero uses the default 30 seconds.
	ErrorBackoff time.Duration
	// Now defaults to time.Now; tests override it to control TTL expiry.
	Now func() time.Time

	mu          sync.RWMutex
	current     *Snapshot
	currentKey  string
	checkedAt   time.Time
	lastErr     error
	lastAttempt time.Time
	group       singleflight.Group
}

// ReportCacheOption configures optional ReportCache behavior.
type ReportCacheOption func(*ReportCache)

// WithReportTTL configures how long a loaded report is trusted before
// revalidating with the source.
func WithReportTTL(d time.Duration) ReportCacheOption {
	return func(c *ReportCache) {
		if d > 0 {
			c.TTL = d
		}
	}
}

// WithReportErrorBackoff configures how long a failed source load is remembered
// before retrying.
func WithReportErrorBackoff(d time.Duration) ReportCacheOption {
	return func(c *ReportCache) {
		if d > 0 {
			c.ErrorBackoff = d
		}
	}
}

// WithReportNow overrides the clock used for TTL and backoff checks.
func WithReportNow(now func() time.Time) ReportCacheOption {
	return func(c *ReportCache) {
		if now != nil {
			c.Now = now
		}
	}
}

// NewReportCache creates a ReportCache backed by source. A nil source serves
// only snapshots computed in memory.
func NewReportCache(source ReportSource, opts ...ReportCacheOption) *ReportCache {
	c := &ReportCache{
		source:       source,
		TTL:          defaultReportTTL,
		ErrorBackoff: defaultReportErrorBackoff,
		Now:          time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Get returns the cached snapshot, revalidating against the source when the
// TTL expires or the cache is cold. Concurrent callers share one source load.
// A clean miss returns (nil, false, nil); a transient source error keeps the
// last good snapshot when one exists.
func (c *ReportCache) Get(ctx context.Context) (*Snapshot, bool, error) {
	if c == nil {
		return nil, false, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if snap, ok, done, err := c.currentState(c.now()); done {
		return snap, ok, err
	}

	value, err, _ := c.group.Do(reportFetchKey, func() (any, error) {
		// The shared load outlives any one caller's request so a visitor who
		// navigates away cannot fail waiters or trigger error backoff. Each
		// source request carries its own timeout.
		return c.refresh(context.WithoutCancel(ctx))
	})
	if err != nil {
		return nil, false, err
	}
	snap, ok := value.(*Snapshot)
	if !ok || snap == nil {
		return nil, false, nil
	}
	return snap, true, nil
}

// ComputeInMemory computes the market-wide report over the small seeded
// database (used by sandbox bootstrap and reset) and stores it directly in
// memory without touching SQLite eval cache tables.
func (c *ReportCache) ComputeInMemory(ctx context.Context, store *db.Store, now time.Time) error {
	if c == nil {
		return errors.New("eval report cache: nil cache")
	}
	if store == nil {
		return errors.New("eval report cache: nil store")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	slate, err := LoadMarketSlate(ctx, store, Filter{})
	if err != nil {
		return fmt.Errorf("eval report cache load slate: %w", err)
	}
	report, err := EvaluateSlateWithContext(ctx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	if err != nil {
		return fmt.Errorf("eval report cache evaluate slate: %w", err)
	}
	computedAt := now.UTC()
	if now.IsZero() {
		computedAt = c.now().UTC()
	}
	snap := &Snapshot{
		Report:     report,
		Version:    SnapshotVersion,
		ComputedAt: computedAt,
	}
	c.mu.Lock()
	c.current = snap
	c.currentKey = ""
	c.checkedAt = c.now()
	c.lastErr = nil
	c.mu.Unlock()
	return nil
}

// Invalidate clears the in-memory snapshot and revalidation state.
func (c *ReportCache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.current = nil
	c.currentKey = ""
	c.checkedAt = time.Time{}
	c.lastErr = nil
	c.lastAttempt = time.Time{}
	c.mu.Unlock()
}

// currentState reports whether Get can return without calling the source. The
// third return value indicates the result is final: a fresh snapshot, a
// cached miss, or an active error backoff. The fourth return value is the
// remembered error during a cold error backoff.
func (c *ReportCache) currentState(now time.Time) (*Snapshot, bool, bool, error) {
	c.mu.RLock()
	cur := c.current
	checkedAt := c.checkedAt
	lastErr := c.lastErr
	lastAttempt := c.lastAttempt
	c.mu.RUnlock()

	validCur := cur != nil && cur.Version == SnapshotVersion
	if validCur {
		if c.source == nil {
			return cur, true, true, nil
		}
		if !checkedAt.IsZero() && now.Sub(checkedAt) < c.ttl() {
			return cur, true, true, nil
		}
	}
	if c.source == nil {
		return nil, false, true, nil
	}
	if !validCur && !checkedAt.IsZero() && now.Sub(checkedAt) < c.ttl() && lastErr == nil {
		return nil, false, true, nil
	}
	if lastErr != nil && now.Sub(lastAttempt) < c.errorBackoff() {
		if validCur {
			return cur, true, true, nil
		}
		return nil, false, true, lastErr
	}
	return nil, false, false, nil
}

func (c *ReportCache) refresh(ctx context.Context) (*Snapshot, error) {
	if snap, _, done, err := c.currentState(c.now()); done {
		return snap, err
	}

	c.mu.RLock()
	key := c.currentKey
	c.mu.RUnlock()

	snap, newKey, unchanged, err := c.source.Load(ctx, key)
	if err != nil {
		slog.Warn("eval report source load failed", "err", err)
		c.mu.Lock()
		c.lastErr = err
		c.lastAttempt = c.now()
		stale := c.current
		c.mu.Unlock()
		if stale != nil && stale.Version == SnapshotVersion {
			return stale, nil
		}
		return nil, err
	}
	if unchanged {
		c.mu.Lock()
		c.checkedAt = c.now()
		c.lastErr = nil
		stale := c.current
		c.mu.Unlock()
		if stale != nil && stale.Version == SnapshotVersion {
			return stale, nil
		}
		return nil, nil
	}
	if snap == nil || snap.Version != SnapshotVersion {
		c.mu.Lock()
		c.current = nil
		c.currentKey = ""
		c.checkedAt = c.now()
		c.lastErr = nil
		c.mu.Unlock()
		return nil, nil
	}
	c.mu.Lock()
	c.current = snap
	c.currentKey = newKey
	c.checkedAt = c.now()
	c.lastErr = nil
	c.mu.Unlock()
	return snap, nil
}

func (c *ReportCache) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return defaultReportTTL
}

func (c *ReportCache) errorBackoff() time.Duration {
	if c.ErrorBackoff > 0 {
		return c.ErrorBackoff
	}
	return defaultReportErrorBackoff
}

func (c *ReportCache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// FileReportSource reads a SnapshotPayload JSON file from local disk. The file
// modtime and size form the object key so an unchanged file skips reading.
type FileReportSource struct {
	Path string
}

// NewFileReportSource creates a FileReportSource for path.
func NewFileReportSource(path string) *FileReportSource {
	return &FileReportSource{Path: path}
}

// Load reads the local report file when its modtime or size changed.
func (s *FileReportSource) Load(ctx context.Context, currentKey string) (*Snapshot, string, bool, error) {
	if s == nil || strings.TrimSpace(s.Path) == "" {
		return nil, "", false, nil
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, "", false, err
		}
	}
	info, err := os.Stat(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, fmt.Errorf("stat eval report file: %w", err)
	}
	key := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	if currentKey != "" && key == currentKey {
		return nil, key, true, nil
	}
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, fmt.Errorf("read eval report file: %w", err)
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, "", false, err
		}
	}
	snap, ok := decodeSnapshotPayload(data)
	if !ok {
		return nil, "", false, nil
	}
	return snap, key, false, nil
}

// GCSReportSource reads immutable timestamped reports from
// gs://<bucket>/eval/market-eval-<SnapshotVersion>/ using the GCS JSON API.
type GCSReportSource struct {
	client  *http.Client
	baseURL string
	bucket  string
	// Timeout bounds each list or media request. Zero uses 5 seconds.
	Timeout time.Duration
}

// NewGCSReportSource constructs a GCSReportSource against baseURL. A nil
// client uses the metadata-server authenticated client from package lease.
func NewGCSReportSource(client *http.Client, baseURL, bucket string) *GCSReportSource {
	if client == nil {
		if authed, err := lease.DefaultGCSClient(context.Background()); err == nil && authed != nil {
			client = authed
		} else {
			client = &http.Client{Timeout: defaultGCSReportTimeout}
		}
	}
	if baseURL == "" {
		baseURL = gcsReportDefaultBaseURL
	}
	return &GCSReportSource{
		client:  client,
		baseURL: strings.TrimRight(baseURL, "/"),
		bucket:  bucket,
	}
}

func (s *GCSReportSource) prefix() string {
	return "eval/market-eval-" + SnapshotVersion + "/"
}

func (s *GCSReportSource) requestTimeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return defaultGCSReportTimeout
}

// Load lists the version prefix and downloads the newest object unless its
// name matches currentKey.
func (s *GCSReportSource) Load(
	ctx context.Context,
	currentKey string,
) (*Snapshot, string, bool, error) {
	if s == nil || strings.TrimSpace(s.bucket) == "" {
		return nil, "", false, errors.New("gcs report source: bucket is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	latest, err := s.latestName(ctx)
	if err != nil {
		return nil, "", false, err
	}
	if latest == "" {
		return nil, "", false, nil
	}
	if currentKey != "" && latest == currentKey {
		return nil, latest, true, nil
	}
	snap, err := s.download(ctx, latest)
	if err != nil {
		return nil, "", false, err
	}
	if snap == nil {
		return nil, "", false, nil
	}
	return snap, latest, false, nil
}

func (s *GCSReportSource) latestName(ctx context.Context) (string, error) {
	prefix := s.prefix()
	latest := ""
	pageToken := ""
	for {
		pageLatest, nextToken, err := s.latestNamePage(ctx, prefix, pageToken)
		if err != nil {
			return "", err
		}
		if pageLatest > latest {
			latest = pageLatest
		}
		if nextToken == "" {
			return latest, nil
		}
		if nextToken == pageToken {
			return "", fmt.Errorf("gcs report list: repeated page token %q", nextToken)
		}
		pageToken = nextToken
	}
}

func (s *GCSReportSource) latestNamePage(
	ctx context.Context,
	prefix, pageToken string,
) (string, string, error) {
	query := url.Values{}
	query.Set("prefix", prefix)
	query.Set("fields", "items(name),nextPageToken")
	if pageToken != "" {
		query.Set("pageToken", pageToken)
	}
	u := fmt.Sprintf(
		"%s/storage/v1/b/%s/o?%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		query.Encode(),
	)
	snapCtx, cancel := context.WithTimeout(ctx, s.requestTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(snapCtx, http.MethodGet, u, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return "", "", nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", "", fmt.Errorf("gcs report list %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", fmt.Errorf("decode gcs report list: %w", err)
	}
	latest := ""
	for _, item := range payload.Items {
		if strings.HasPrefix(item.Name, prefix) && item.Name > latest {
			latest = item.Name
		}
	}
	return latest, payload.NextPageToken, nil
}

func (s *GCSReportSource) download(ctx context.Context, name string) (*Snapshot, error) {
	u := fmt.Sprintf(
		"%s/storage/v1/b/%s/o/%s?alt=media",
		s.baseURL,
		url.PathEscape(s.bucket),
		url.PathEscape(name),
	)
	snapCtx, cancel := context.WithTimeout(ctx, s.requestTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(snapCtx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("gcs report download %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReportObjectBytes))
	if err != nil {
		return nil, fmt.Errorf("read gcs report object: %w", err)
	}
	snap, ok := decodeSnapshotPayload(data)
	if !ok {
		return nil, nil
	}
	return snap, nil
}
