package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/prodclone"
)

func TestCloneStageViewsOnlyIncludePresentFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "before.db"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "after.db"), nil, 0o600))

	views := cloneStageViews(dir, prodclone.StageBefore)
	require.Len(t, views, 2)
	assert.Equal(t, "Before", views[0].Phase)
	assert.True(t, views[0].Current)
	assert.Equal(t, "After", views[1].Phase)
	assert.False(t, views[1].Current)
}

func TestCloneSelectStageSwitchesToSiblingDB(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	duringDB := filepath.Join(dir, "during.db")
	require.NoError(t, os.WriteFile(duringDB, nil, 0o600))

	switched := make(chan string, 1)
	runtime := &cloneRuntime{
		dir:    dir,
		logger: zerolog.Nop(),
		state: prodclone.State{
			Stage: prodclone.StageBefore,
			Now:   time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC),
		},
		onSwitch: func(nextDB string) { switched <- nextDB },
	}

	form := url.Values{"stage": {"during"}}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/dev/sandbox/stage", strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	runtime.selectStage(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "true", rec.Header().Get("Hx-Refresh"))
	select {
	case got := <-switched:
		assert.Equal(t, duringDB, got)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stage switch")
	}

	badForm := url.Values{"stage": {"morning"}}
	badReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/dev/sandbox/stage", strings.NewReader(badForm.Encode()),
	)
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRec := httptest.NewRecorder()
	runtime.selectStage(badRec, badReq)
	assert.Equal(t, http.StatusUnprocessableEntity, badRec.Code)

	missingForm := url.Values{"stage": {"after"}}
	missingReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/dev/sandbox/stage", strings.NewReader(missingForm.Encode()),
	)
	missingReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	missingRec := httptest.NewRecorder()
	runtime.selectStage(missingRec, missingReq)
	assert.Equal(t, http.StatusNotFound, missingRec.Code)
}

func TestCloneMountsPhoneViewRoute(t *testing.T) {
	t.Parallel()

	renderer, err := sharedServerRenderer()
	require.NoError(t, err)
	runtime := &cloneRuntime{renderer: renderer}
	mux := http.NewServeMux()
	runtime.MountRoutes(mux)

	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/dev/sandbox/phone?to=%2Frecord", nil,
	)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code,
		"the clone mounts the phone route behind the signed-in check")
}

func TestCloneChromeUsesStageLabel(t *testing.T) {
	t.Parallel()

	runtime := &cloneRuntime{state: prodclone.State{Stage: prodclone.StageDuring}}
	chrome := runtime.Chrome(t.Context())
	require.NotNil(t, chrome)
	assert.Equal(t, "During", chrome.StageLabel)
}
