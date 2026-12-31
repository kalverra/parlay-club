package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

type fakeGCS struct {
	mu        sync.Mutex
	bucket    string
	objects   map[string][]byte
	listCode  int
	mediaCode int
	listGate  <-chan struct{}
	started   chan struct{}
	pageSize  int

	listCalls  atomic.Int32
	mediaCalls atomic.Int32
}

func newFakeGCS() *fakeGCS {
	return &fakeGCS{
		bucket:  "test-bucket",
		objects: make(map[string][]byte),
	}
}

func (f *fakeGCS) put(name string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[name] = data
}

func (f *fakeGCS) setStatuses(listCode, mediaCode int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCode = listCode
	f.mediaCode = mediaCode
}

func (f *fakeGCS) setListGate(gate <-chan struct{}, started chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listGate = gate
	f.started = started
}

func (f *fakeGCS) setPageSize(size int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pageSize = size
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("alt") != "media" {
		f.listCalls.Add(1)
		f.mu.Lock()
		code := f.listCode
		gate := f.listGate
		started := f.started
		f.mu.Unlock()
		if started != nil {
			select {
			case started <- struct{}{}:
			default:
			}
		}
		if gate != nil {
			<-gate
		}
		if code != 0 {
			w.WriteHeader(code)
			return
		}
		if got := r.URL.Query().Get("fields"); got != "items(name),nextPageToken" {
			http.Error(w, "unexpected fields "+got, http.StatusBadRequest)
			return
		}
		prefix := r.URL.Query().Get("prefix")
		f.mu.Lock()
		names := make([]string, 0, len(f.objects))
		for name := range f.objects {
			if strings.HasPrefix(name, prefix) {
				names = append(names, name)
			}
		}
		pageSize := f.pageSize
		f.mu.Unlock()
		slices.Sort(names)
		start := 0
		if token := r.URL.Query().Get("pageToken"); token != "" {
			parsed, err := strconv.Atoi(token)
			if err != nil {
				http.Error(w, "bad page token "+token, http.StatusBadRequest)
				return
			}
			start = parsed
		}
		if start > len(names) {
			start = len(names)
		}
		end := len(names)
		if pageSize > 0 && start+pageSize < end {
			end = start + pageSize
		}
		items := make([]map[string]string, 0, end-start)
		for _, name := range names[start:end] {
			items = append(items, map[string]string{"name": name})
		}
		body := map[string]any{"items": items}
		if end < len(names) {
			body["nextPageToken"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(body)
		return
	}

	f.mediaCalls.Add(1)
	f.mu.Lock()
	code := f.mediaCode
	f.mu.Unlock()
	if code != 0 {
		w.WriteHeader(code)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/storage/v1/b/"+f.bucket+"/o/")
	f.mu.Lock()
	data, ok := f.objects[name]
	f.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write(data)
}

func testPayloadJSON(
	t *testing.T,
	version string,
	computedAt time.Time,
	finalGames int,
) []byte {
	t.Helper()
	data, err := json.Marshal(SnapshotPayload{
		Version:    version,
		ComputedAt: computedAt,
		Report: Report{
			Coverage: DataCoverage{FinalGames: finalGames},
		},
	})
	require.NoError(t, err)
	return data
}

func marketEvalObject(ts string) string {
	return "eval/market-eval-" + SnapshotVersion + "/" + ts + ".json"
}

func startFakeGCS(t *testing.T, fake *fakeGCS) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return server
}

func TestReportCacheGCSLifecycle(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	fake := newFakeGCS()
	fake.put(marketEvalObject("20261228T010000Z"), testPayloadJSON(t, SnapshotVersion, t1, 3))
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportTTL(15*time.Minute),
		WithReportNow(func() time.Time { return now }),
	)

	snap, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.Equal(t, 3, snap.Report.Coverage.FinalGames)
	assert.True(t, t1.Equal(snap.ComputedAt))
	assert.Equal(t, int32(1), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())

	// Warm TTL hit makes no HTTP calls.
	now = now.Add(14 * time.Minute)
	warm, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, snap, warm)
	assert.Equal(t, int32(1), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())

	// TTL expiry with an unchanged latest object lists only.
	now = now.Add(2 * time.Minute)
	revalidated, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, snap, revalidated)
	assert.Equal(t, int32(2), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())

	// A newer object downloads and swaps the cached snapshot.
	fake.put(marketEvalObject("20261229T010000Z"), testPayloadJSON(t, SnapshotVersion, t2, 7))
	now = now.Add(16 * time.Minute)
	updated, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, updated)
	assert.Equal(t, 7, updated.Report.Coverage.FinalGames)
	assert.True(t, t2.Equal(updated.ComputedAt))
	assert.Equal(t, int32(3), fake.listCalls.Load())
	assert.Equal(t, int32(2), fake.mediaCalls.Load())
}

func TestReportCacheGCSPaginatesList(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	tLatest := t1.Add(48 * time.Hour)
	fake := newFakeGCS()
	fake.setPageSize(2)
	for i, ts := range []string{
		"20261226T010000Z",
		"20261227T010000Z",
		"20261228T010000Z",
		"20261229T010000Z",
		"20261230T010000Z",
	} {
		finalGames := i + 1
		if ts == "20261230T010000Z" {
			finalGames = 42
		}
		fake.put(
			marketEvalObject(ts),
			testPayloadJSON(t, SnapshotVersion, tLatest, finalGames),
		)
	}
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportNow(func() time.Time { return now }),
	)

	snap, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.Equal(t, 42, snap.Report.Coverage.FinalGames)
	assert.Equal(t, int32(3), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())
}

func TestReportCacheGCSUnavailableCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		setup       func(t *testing.T, fake *fakeGCS)
		wantList    int32
		wantMedia   int32
		recoverable bool
	}{
		{
			name:        "empty prefix",
			setup:       func(*testing.T, *fakeGCS) {},
			wantList:    1,
			recoverable: true,
		},
		{
			name: "list not found",
			setup: func(_ *testing.T, fake *fakeGCS) {
				fake.setStatuses(http.StatusNotFound, 0)
			},
			wantList: 1,
		},
		{
			name: "media not found",
			setup: func(t *testing.T, fake *fakeGCS) {
				t.Helper()
				fake.put(
					marketEvalObject("20261228T010000Z"),
					testPayloadJSON(t, SnapshotVersion, time.Now().UTC(), 2),
				)
				fake.setStatuses(0, http.StatusNotFound)
			},
			wantList:  1,
			wantMedia: 1,
		},
		{
			name: "version mismatch",
			setup: func(t *testing.T, fake *fakeGCS) {
				t.Helper()
				fake.put(
					marketEvalObject("20261228T010000Z"),
					testPayloadJSON(t, "v3", time.Now().UTC(), 2),
				)
			},
			wantList:  1,
			wantMedia: 1,
		},
		{
			name: "corrupt json",
			setup: func(_ *testing.T, fake *fakeGCS) {
				fake.put(marketEvalObject("20261228T010000Z"), []byte("{not-json"))
			},
			wantList:  1,
			wantMedia: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeGCS()
			tc.setup(t, fake)
			server := startFakeGCS(t, fake)

			now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
			cache := NewReportCache(
				NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
				WithReportNow(func() time.Time { return now }),
			)

			snap, ok, err := cache.Get(t.Context())
			require.NoError(t, err)
			assert.False(t, ok)
			assert.Nil(t, snap)
			assert.Equal(t, tc.wantList, fake.listCalls.Load())
			assert.Equal(t, tc.wantMedia, fake.mediaCalls.Load())

			// A clean miss is cached for the TTL so repeated visits do not hammer GCS.
			snap, ok, err = cache.Get(t.Context())
			require.NoError(t, err)
			assert.False(t, ok)
			assert.Nil(t, snap)
			assert.Equal(t, tc.wantList, fake.listCalls.Load())

			if tc.recoverable {
				fake.put(
					marketEvalObject("20261228T010000Z"),
					testPayloadJSON(t, SnapshotVersion, now, 5),
				)
				now = now.Add(16 * time.Minute)
				snap, ok, err = cache.Get(t.Context())
				require.NoError(t, err)
				require.True(t, ok)
				require.NotNil(t, snap)
				assert.Equal(t, 5, snap.Report.Coverage.FinalGames)
				assert.Equal(t, int32(2), fake.listCalls.Load())
				assert.Equal(t, int32(1), fake.mediaCalls.Load())
			}
		})
	}
}

func TestReportCacheGCSStaleOnError(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	fake := newFakeGCS()
	fake.put(marketEvalObject("20261228T010000Z"), testPayloadJSON(t, SnapshotVersion, t1, 3))
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportTTL(15*time.Minute),
		WithReportErrorBackoff(30*time.Second),
		WithReportNow(func() time.Time { return now }),
	)

	first, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, first)

	// A list 5xx past TTL keeps serving the last good snapshot.
	now = now.Add(16 * time.Minute)
	fake.setStatuses(http.StatusInternalServerError, 0)
	stale, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, first, stale)
	assert.Equal(t, int32(2), fake.listCalls.Load())

	// Within the error backoff, no new HTTP call is made.
	stale, ok, err = cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, first, stale)
	assert.Equal(t, int32(2), fake.listCalls.Load())

	// Once backoff clears and the newer object downloads successfully, the cache swaps.
	fake.put(marketEvalObject("20261229T010000Z"), testPayloadJSON(t, SnapshotVersion, t2, 8))
	fake.setStatuses(0, 0)
	now = now.Add(31 * time.Second)
	updated, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, updated)
	assert.Equal(t, 8, updated.Report.Coverage.FinalGames)
	assert.True(t, t2.Equal(updated.ComputedAt))
}

func TestReportCacheGCSMediaErrorKeepsStale(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	fake := newFakeGCS()
	fake.put(marketEvalObject("20261228T010000Z"), testPayloadJSON(t, SnapshotVersion, t1, 3))
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportTTL(15*time.Minute),
		WithReportErrorBackoff(30*time.Second),
		WithReportNow(func() time.Time { return now }),
	)

	first, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, first)

	fake.put(marketEvalObject("20261229T010000Z"), testPayloadJSON(t, SnapshotVersion, t2, 9))
	fake.setStatuses(0, http.StatusServiceUnavailable)
	now = now.Add(16 * time.Minute)
	stale, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, first, stale)
	assert.Equal(t, int32(2), fake.listCalls.Load())
	assert.Equal(t, int32(2), fake.mediaCalls.Load())
}

func TestReportCacheGCSColdErrorBackoff(t *testing.T) {
	t.Parallel()

	fake := newFakeGCS()
	fake.setStatuses(http.StatusBadGateway, 0)
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportErrorBackoff(20*time.Second),
		WithReportNow(func() time.Time { return now }),
	)

	snap, ok, err := cache.Get(t.Context())
	require.Error(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)
	assert.Equal(t, int32(1), fake.listCalls.Load())

	// Immediate retry is suppressed during error backoff.
	snap, ok, err = cache.Get(t.Context())
	require.Error(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)
	assert.Equal(t, int32(1), fake.listCalls.Load())

	fake.put(marketEvalObject("20261228T010000Z"), testPayloadJSON(t, SnapshotVersion, now, 4))
	fake.setStatuses(0, 0)
	now = now.Add(21 * time.Second)
	snap, ok, err = cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.Equal(t, 4, snap.Report.Coverage.FinalGames)
	assert.Equal(t, int32(2), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())
}

func TestReportCacheSingleflightCoalesces(t *testing.T) {
	t.Parallel()

	fake := newFakeGCS()
	fake.put(
		marketEvalObject("20261228T010000Z"),
		testPayloadJSON(t, SnapshotVersion, time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC), 3),
	)
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	fake.setListGate(gate, started)
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportNow(func() time.Time { return now }),
	)

	const workers = 8
	ready := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	snaps := make([]*Snapshot, workers)
	oks := make([]bool, workers)
	errs := make([]error, workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			<-ready
			snaps[idx], oks[idx], errs[idx] = cache.Get(t.Context())
		}(i)
	}
	close(ready)
	<-started
	time.Sleep(20 * time.Millisecond)
	close(gate)
	wg.Wait()

	for i := range workers {
		require.NoError(t, errs[i])
		require.True(t, oks[i])
		require.NotNil(t, snaps[i])
		assert.Equal(t, 3, snaps[i].Report.Coverage.FinalGames)
	}
	assert.Equal(t, int32(1), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())
}

func TestReportCacheCanceledCallerDoesNotPoisonRefresh(t *testing.T) {
	t.Parallel()

	fake := newFakeGCS()
	fake.put(
		marketEvalObject("20261228T010000Z"),
		testPayloadJSON(t, SnapshotVersion, time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC), 3),
	)
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	fake.setListGate(gate, started)
	server := startFakeGCS(t, fake)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewGCSReportSource(server.Client(), server.URL, "test-bucket"),
		WithReportNow(func() time.Time { return now }),
	)

	type result struct {
		snap *Snapshot
		ok   bool
		err  error
	}
	first := make(chan result, 1)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		snap, ok, err := cache.Get(ctx)
		first <- result{snap: snap, ok: ok, err: err}
	}()
	<-started

	second := make(chan result, 1)
	go func() {
		snap, ok, err := cache.Get(t.Context())
		second <- result{snap: snap, ok: ok, err: err}
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	close(gate)

	for name, ch := range map[string]chan result{"first": first, "second": second} {
		got := <-ch
		require.NoError(t, got.err, name)
		require.True(t, got.ok, name)
		require.NotNil(t, got.snap, name)
		assert.Equal(t, 3, got.snap.Report.Coverage.FinalGames, name)
	}
	assert.Equal(t, int32(1), fake.listCalls.Load())
	assert.Equal(t, int32(1), fake.mediaCalls.Load())

	// The successful shared load left no error backoff behind.
	third, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, third)
	assert.Equal(t, int32(1), fake.listCalls.Load())
}

func TestFileReportSourceLoadsAndTracksKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "market-eval.json")
	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)

	require.NoError(t, os.WriteFile(path, testPayloadJSON(t, SnapshotVersion, t1, 4), 0o600))
	require.NoError(t, os.Chtimes(path, t1, t1))

	source := NewFileReportSource(path)
	snap, key, unchanged, err := source.Load(t.Context(), "")
	require.NoError(t, err)
	assert.False(t, unchanged)
	require.NotNil(t, snap)
	require.NotEmpty(t, key)
	assert.Equal(t, 4, snap.Report.Coverage.FinalGames)
	assert.True(t, t1.Equal(snap.ComputedAt))

	snap, sameKey, unchanged, err := source.Load(t.Context(), key)
	require.NoError(t, err)
	assert.True(t, unchanged)
	assert.Nil(t, snap)
	assert.Equal(t, key, sameKey)

	require.NoError(t, os.WriteFile(path, testPayloadJSON(t, SnapshotVersion, t2, 9), 0o600))
	require.NoError(t, os.Chtimes(path, t2, t2))
	snap, nextKey, unchanged, err := source.Load(t.Context(), key)
	require.NoError(t, err)
	assert.False(t, unchanged)
	require.NotNil(t, snap)
	assert.NotEqual(t, key, nextKey)
	assert.Equal(t, 9, snap.Report.Coverage.FinalGames)
	assert.True(t, t2.Equal(snap.ComputedAt))
}

func TestFileReportSourceCleanMisses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path func(t *testing.T) string
		ctx  func() context.Context
	}{
		{
			name: "missing file",
			path: func(t *testing.T) string {
				t.Helper()
				return filepath.Join(t.TempDir(), "missing.json")
			},
			ctx: context.Background,
		},
		{
			name: "empty path",
			path: func(*testing.T) string { return "" },
			ctx:  context.Background,
		},
		{
			name: "corrupt json",
			path: func(t *testing.T) string {
				t.Helper()
				path := filepath.Join(t.TempDir(), "corrupt.json")
				require.NoError(t, os.WriteFile(path, []byte("{not-json"), 0o600))
				return path
			},
			ctx: context.Background,
		},
		{
			name: "version mismatch",
			path: func(t *testing.T) string {
				t.Helper()
				path := filepath.Join(t.TempDir(), "old.json")
				require.NoError(t, os.WriteFile(
					path,
					testPayloadJSON(t, "v3", time.Now().UTC(), 2),
					0o600,
				))
				return path
			},
			ctx: context.Background,
		},
		{
			name: "canceled context",
			path: func(t *testing.T) string {
				t.Helper()
				path := filepath.Join(t.TempDir(), "canceled.json")
				require.NoError(t, os.WriteFile(
					path,
					testPayloadJSON(t, SnapshotVersion, time.Now().UTC(), 2),
					0o600,
				))
				return path
			},
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			source := NewFileReportSource(tc.path(t))
			snap, key, unchanged, err := source.Load(tc.ctx(), "")
			if tc.name == "canceled context" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			assert.False(t, unchanged)
			assert.Nil(t, snap)
			assert.Empty(t, key)
		})
	}
}

func TestReportCacheFileSourceReloadsOnChange(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "market-eval.json")
	t1 := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	require.NoError(t, os.WriteFile(path, testPayloadJSON(t, SnapshotVersion, t1, 2), 0o600))
	require.NoError(t, os.Chtimes(path, t1, t1))

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cache := NewReportCache(
		NewFileReportSource(path),
		WithReportTTL(15*time.Minute),
		WithReportNow(func() time.Time { return now }),
	)

	first, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, first)
	assert.Equal(t, 2, first.Report.Coverage.FinalGames)

	now = now.Add(16 * time.Minute)
	unchanged, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, first, unchanged)

	require.NoError(t, os.WriteFile(path, testPayloadJSON(t, SnapshotVersion, t2, 6), 0o600))
	require.NoError(t, os.Chtimes(path, t2, t2))
	now = now.Add(16 * time.Minute)
	updated, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, updated)
	assert.Equal(t, 6, updated.Report.Coverage.FinalGames)
	assert.True(t, t2.Equal(updated.ComputedAt))
}

func TestReportCacheComputeInMemory(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	t.Cleanup(func() {
		_ = store.Close()
		_ = database.Close()
	})

	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	clock := now
	cache := NewReportCache(nil, WithReportNow(func() time.Time { return clock }))

	require.NoError(t, cache.ComputeInMemory(ctx, store, now))
	snap, ok, err := cache.Get(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.Equal(t, SnapshotVersion, snap.Version)
	assert.True(t, now.Equal(snap.ComputedAt))
	assert.Equal(t, 1, snap.Report.Coverage.TotalGames)
	assert.Equal(t, 1, snap.Report.Coverage.FinalGames)

	// With no source, the in-memory snapshot survives TTL expiry.
	clock = now.Add(24 * time.Hour)
	stale, ok, err := cache.Get(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Same(t, snap, stale)

	cache.Invalidate()
	snap, ok, err = cache.Get(ctx)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)

	require.Error(t, cache.ComputeInMemory(ctx, nil, now))
}

func TestReportCacheNilAndEmpty(t *testing.T) {
	t.Parallel()

	var nilCache *ReportCache
	snap, ok, err := nilCache.Get(t.Context())
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)
	nilCache.Invalidate()

	empty := NewReportCache(nil)
	snap, ok, err = empty.Get(t.Context())
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)
	require.Error(t, empty.ComputeInMemory(t.Context(), nil, time.Now()))
	require.Error(t, empty.ComputeInMemory(t.Context(), nil, time.Time{}))
}

func TestDecodeSnapshotPayloadRejectsBadData(t *testing.T) {
	t.Parallel()

	snap, ok := decodeSnapshotPayload([]byte("{"))
	assert.False(t, ok)
	assert.Nil(t, snap)

	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(SnapshotPayload{Version: SnapshotVersion}))
	snap, ok = decodeSnapshotPayload(buf.Bytes())
	assert.True(t, ok)
	require.NotNil(t, snap)

	_, ok = decodeSnapshotPayload([]byte(`{"version":"other"}`))
	assert.False(t, ok)
	for _, old := range []string{"v2", "v3", "v4"} {
		_, ok = decodeSnapshotPayload([]byte(`{"version":"` + old + `"}`))
		assert.False(t, ok, "old snapshot version %s must be rejected", old)
	}
}

func TestSnapshotVersionPinned(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "v5", SnapshotVersion)
}
