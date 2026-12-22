package lease_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/lease"
)

func TestParseGCSReplicaURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		url        string
		wantBucket string
		wantObject string
		wantErr    bool
	}{
		{
			name:       "standard prefix",
			url:        "gs://parlay-club-parlay-litestream/parlay-recovered-20261130",
			wantBucket: "parlay-club-parlay-litestream",
			wantObject: "parlay-recovered-20261130/writer.lock",
		},
		{
			name:       "trailing slash",
			url:        "gs://parlay-club-parlay-litestream/parlay.db/",
			wantBucket: "parlay-club-parlay-litestream",
			wantObject: "parlay.db/writer.lock",
		},
		{
			name:       "bucket root",
			url:        "gs://parlay-club-parlay-litestream",
			wantBucket: "parlay-club-parlay-litestream",
			wantObject: "writer.lock",
		},
		{
			name:    "file scheme rejected",
			url:     "file:///tmp/replica",
			wantErr: true,
		},
		{
			name:    "empty rejected",
			url:     "",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			bucket, obj, err := lease.ParseGCSReplicaURL(tc.url)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantBucket, bucket)
			assert.Equal(t, tc.wantObject, obj)
		})
	}
}

type fakeGCS struct {
	mu          sync.Mutex
	exists      bool
	generation  int64
	body        []byte
	drainExists bool
	onRead      func(reads int)
	reads       int
}

func (f *fakeGCS) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		// Upload endpoint: POST /upload/storage/v1/b/{bucket}/o
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/upload/storage/v1/b/") {
			wantGenStr := r.URL.Query().Get("ifGenerationMatch")
			wantGen, err := strconv.ParseInt(wantGenStr, 10, 64)
			if err != nil {
				http.Error(w, "bad ifGenerationMatch", http.StatusBadRequest)
				return
			}
			currentGen := int64(0)
			if f.exists {
				currentGen = f.generation
			}
			if wantGen != currentGen {
				http.Error(w, "precondition failed", http.StatusPreconditionFailed)
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			f.exists = true
			f.generation++
			f.body = data
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"generation": strconv.FormatInt(f.generation, 10),
			})
			return
		}

		// Metadata or media GET: /storage/v1/b/{bucket}/o/{object}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/storage/v1/b/") {
			if strings.HasSuffix(r.URL.Path, "drain.req") {
				if !f.drainExists {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"name": "drain.req"})
				return
			}
			f.reads++
			if f.onRead != nil {
				f.onRead(f.reads)
			}
			if !f.exists {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			if r.URL.Query().Get("alt") == "media" {
				w.Header().Set("X-Goog-Generation", strconv.FormatInt(f.generation, 10))
				_, _ = w.Write(f.body)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"generation": strconv.FormatInt(f.generation, 10),
			})
			return
		}

		// DELETE /storage/v1/b/{bucket}/o/{object}
		if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/storage/v1/b/") {
			if strings.HasSuffix(r.URL.Path, "drain.req") {
				if !f.drainExists {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				f.drainExists = false
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if !f.exists {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			wantGenStr := r.URL.Query().Get("ifGenerationMatch")
			wantGen, err := strconv.ParseInt(wantGenStr, 10, 64)
			if err != nil {
				http.Error(w, "bad ifGenerationMatch", http.StatusBadRequest)
				return
			}
			if wantGen != f.generation {
				http.Error(w, "precondition failed", http.StatusPreconditionFailed)
				return
			}
			f.exists = false
			f.body = nil
			w.WriteHeader(http.StatusNoContent)
			return
		}

		http.Error(w, "unsupported", http.StatusMethodNotAllowed)
	})
}

func TestAcquire(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

	cases := []struct {
		name        string
		setup       func(f *fakeGCS)
		waitTimeout time.Duration
		wantErr     error
		wantGen     int64
		wantHoldr   string
	}{
		{
			name:      "empty bucket acquires immediately",
			setup:     func(_ *fakeGCS) {},
			wantGen:   1,
			wantHoldr: "inst-b",
		},
		{
			name: "active lease held by another instance returns ErrLeaseHeld",
			setup: func(f *fakeGCS) {
				f.exists = true
				f.generation = 4
				f.body, _ = json.Marshal(lease.Record{
					Holder:    "inst-a",
					ExpiresAt: now.Add(30 * time.Second),
				})
			},
			wantErr: lease.ErrLeaseHeld,
		},
		{
			name: "active lease released during wait succeeds",
			setup: func(f *fakeGCS) {
				f.exists = true
				f.generation = 4
				f.body, _ = json.Marshal(lease.Record{
					Holder:    "inst-a",
					ExpiresAt: now.Add(30 * time.Second),
				})
				f.onRead = func(reads int) {
					if reads >= 2 {
						f.exists = false
						f.body = nil
					}
				}
			},
			waitTimeout: 500 * time.Millisecond,
			wantGen:     5,
			wantHoldr:   "inst-b",
		},
		{
			name: "expired lease is stolen via CAS",
			setup: func(f *fakeGCS) {
				f.exists = true
				f.generation = 7
				f.body, _ = json.Marshal(lease.Record{
					Holder:    "inst-dead",
					ExpiresAt: now.Add(-5 * time.Second),
				})
			},
			wantGen:   8,
			wantHoldr: "inst-b",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gcs := &fakeGCS{}
			tc.setup(gcs)
			srv := httptest.NewServer(gcs.handler())
			defer srv.Close()

			store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
			mgr := lease.NewManager(store, "inst-b", 45*time.Second)
			mgr.Now = func() time.Time { return now }

			waitTimeout := tc.waitTimeout
			if waitTimeout == 0 {
				waitTimeout = 25 * time.Millisecond
			}
			state, err := mgr.Acquire(context.Background(), waitTimeout, 5*time.Millisecond)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Contains(t, err.Error(), "holder=inst-a")
				assert.Contains(t, err.Error(), "expires_at=2026-11-30T15:00:30Z")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantHoldr, state.Holder)
			assert.Equal(t, tc.wantGen, state.Generation)
		})
	}

	t.Run("OnWait fires once per holder change", func(t *testing.T) {
		t.Parallel()

		gcs := &fakeGCS{
			exists:     true,
			generation: 4,
		}
		gcs.body, _ = json.Marshal(lease.Record{
			Holder:    "inst-a",
			ExpiresAt: now.Add(30 * time.Second),
		})
		gcs.onRead = func(reads int) {
			switch reads {
			case 2:
				// Same holder renews: should not re-trigger OnWait.
				gcs.generation = 5
				gcs.body, _ = json.Marshal(lease.Record{
					Holder:    "inst-a",
					ExpiresAt: now.Add(45 * time.Second),
				})
			case 3:
				// Different holder takes over: should trigger OnWait once for inst-c.
				gcs.generation = 6
				gcs.body, _ = json.Marshal(lease.Record{
					Holder:    "inst-c",
					ExpiresAt: now.Add(45 * time.Second),
				})
			case 4:
				gcs.exists = false
				gcs.body = nil
			}
		}

		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-b", 45*time.Second)
		mgr.Now = func() time.Time { return now }

		var waited []lease.Record
		mgr.OnWait = func(rec lease.Record) {
			waited = append(waited, rec)
		}

		st, err := mgr.Acquire(context.Background(), 200*time.Millisecond, 5*time.Millisecond)
		require.NoError(t, err)
		assert.Equal(t, "inst-b", st.Holder)
		require.Len(t, waited, 2)
		assert.Equal(t, "inst-a", waited[0].Holder)
		assert.Equal(t, "inst-c", waited[1].Holder)
	})
}

func TestRenewAndRelease(t *testing.T) {
	t.Parallel()

	t.Run("renew updates generation and expiry", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

		gcs := &fakeGCS{}
		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-a", 45*time.Second)
		mgr.Now = func() time.Time { return now }

		state, err := mgr.Acquire(context.Background(), 10*time.Millisecond, 2*time.Millisecond)
		require.NoError(t, err)
		assert.Equal(t, int64(1), state.Generation)

		now = now.Add(15 * time.Second)
		next, err := mgr.Renew(context.Background(), state)
		require.NoError(t, err)
		assert.Equal(t, int64(2), next.Generation)
		assert.Equal(t, now.Add(45*time.Second), next.ExpiresAt)

		// Release deletes the lock cleanly.
		require.NoError(t, mgr.Release(context.Background(), next))
		assert.False(t, gcs.exists)
	})

	t.Run("renew returns ErrLeaseLost when stolen", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

		gcs := &fakeGCS{}
		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-a", 45*time.Second)
		mgr.Now = func() time.Time { return now }

		state, err := mgr.Acquire(context.Background(), 10*time.Millisecond, 2*time.Millisecond)
		require.NoError(t, err)

		// Simulate another instance stealing the lock.
		gcs.mu.Lock()
		gcs.generation = 99
		gcs.body, _ = json.Marshal(lease.Record{Holder: "inst-b", ExpiresAt: now.Add(45 * time.Second)})
		gcs.mu.Unlock()

		_, err = mgr.Renew(context.Background(), state)
		require.ErrorIs(t, err, lease.ErrLeaseLost)

		// Release by old holder must NOT delete inst-b's lock.
		require.NoError(t, mgr.Release(context.Background(), state))
		assert.True(t, gcs.exists)
		assert.Equal(t, int64(99), gcs.generation)
	})
}

func TestDrainSignal(t *testing.T) {
	t.Parallel()

	t.Run("consume and clear drain object", func(t *testing.T) {
		t.Parallel()

		gcs := &fakeGCS{}
		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-a", 45*time.Second)

		drained, err := mgr.ConsumeDrain(context.Background())
		require.NoError(t, err)
		assert.False(t, drained)

		gcs.mu.Lock()
		gcs.drainExists = true
		gcs.mu.Unlock()

		drained, err = mgr.ConsumeDrain(context.Background())
		require.NoError(t, err)
		assert.True(t, drained)
		assert.False(t, gcs.drainExists)

		gcs.mu.Lock()
		gcs.drainExists = true
		gcs.mu.Unlock()
		require.NoError(t, mgr.ClearDrain(context.Background()))
		assert.False(t, gcs.drainExists)
	})

	t.Run("watcher invokes onDrain and stops", func(t *testing.T) {
		t.Parallel()

		gcs := &fakeGCS{}
		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-a", 45*time.Second)
		st, err := mgr.Acquire(context.Background(), 10*time.Millisecond, 2*time.Millisecond)
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		drainedCh := make(chan struct{}, 1)
		w := lease.NewWatcher(mgr, t.TempDir()+"/.writer.lease", st, 15*time.Millisecond, nil)
		w.SetDrainPollInterval(15 * time.Millisecond)
		w.SetOnDrain(func() {
			select {
			case drainedCh <- struct{}{}:
			default:
			}
			cancel()
		})

		done := make(chan struct{})
		go func() {
			defer close(done)
			w.Run(ctx)
		}()

		gcs.mu.Lock()
		gcs.drainExists = true
		gcs.mu.Unlock()

		select {
		case <-drainedCh:
		case <-time.After(time.Second):
			t.Fatal("expected watcher to invoke onDrain")
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("expected watcher Run to exit after onDrain")
		}
		assert.False(t, gcs.drainExists)
	})

	t.Run("watcher detects drain faster than renew interval", func(t *testing.T) {
		t.Parallel()

		gcs := &fakeGCS{}
		srv := httptest.NewServer(gcs.handler())
		defer srv.Close()

		store := lease.NewGCSStore(srv.Client(), srv.URL, "test-bucket", "parlay/writer.lock")
		mgr := lease.NewManager(store, "inst-a", 45*time.Second)
		st, err := mgr.Acquire(context.Background(), 10*time.Millisecond, 2*time.Millisecond)
		require.NoError(t, err)
		require.Equal(t, int64(1), st.Generation)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		drainedCh := make(chan struct{}, 1)
		w := lease.NewWatcher(mgr, t.TempDir()+"/.writer.lease", st, 500*time.Millisecond, nil)
		w.SetDrainPollInterval(20 * time.Millisecond)
		w.SetOnDrain(func() {
			select {
			case drainedCh <- struct{}{}:
			default:
			}
			cancel()
		})

		done := make(chan struct{})
		go func() {
			defer close(done)
			w.Run(ctx)
		}()

		gcs.mu.Lock()
		gcs.drainExists = true
		gcs.mu.Unlock()

		select {
		case <-drainedCh:
		case <-time.After(250 * time.Millisecond):
			t.Fatal("expected watcher to invoke onDrain before renew interval")
		}
		select {
		case <-done:
		case <-time.After(250 * time.Millisecond):
			t.Fatal("expected watcher Run to exit after onDrain")
		}

		gcs.mu.Lock()
		gen := gcs.generation
		drainExists := gcs.drainExists
		gcs.mu.Unlock()
		assert.Equal(t, int64(1), gen, "drain should fire before any renewal")
		assert.False(t, drainExists)
	})
}
