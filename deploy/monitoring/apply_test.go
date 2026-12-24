package monitoring_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeGcloud struct {
	t   *testing.T
	dir string
}

type fakeGcloudState struct {
	Channel        string           `json:"channel"`
	Metrics        []map[string]any `json:"metrics"`
	Policies       []map[string]any `json:"policies"`
	Dashboards     []map[string]any `json:"dashboards"`
	BillingAccount string           `json:"billingAccount"`
	Budget         string           `json:"budget"`
}

func newFakeGcloud(t *testing.T) *fakeGcloud {
	t.Helper()

	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	require.NoError(t, os.MkdirAll(binDir, 0o750))
	script, err := os.ReadFile("testdata/fake-gcloud")
	require.NoError(t, err)
	//nolint:gosec // the fake gcloud script must be executable for the test.
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "gcloud"), script, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "state"), 0o750))

	f := &fakeGcloud{t: t, dir: dir}
	f.writeState(&fakeGcloudState{
		Metrics:        []map[string]any{},
		Policies:       []map[string]any{},
		Dashboards:     []map[string]any{},
		BillingAccount: "123",
		Budget:         "billingAccounts/123/budgets/1",
	})
	return f
}

func (f *fakeGcloud) statePath() string {
	return filepath.Join(f.dir, "state", "state.json")
}

func (f *fakeGcloud) logPath() string {
	return filepath.Join(f.dir, "gcloud.log")
}

func (f *fakeGcloud) readState() *fakeGcloudState {
	data, err := os.ReadFile(f.statePath())
	require.NoError(f.t, err)
	var state fakeGcloudState
	require.NoError(f.t, json.Unmarshal(data, &state))
	return &state
}

func (f *fakeGcloud) writeState(state *fakeGcloudState) {
	data, err := json.MarshalIndent(state, "", "  ")
	require.NoError(f.t, err)
	require.NoError(f.t, os.WriteFile(f.statePath(), data, 0o600))
}

func (f *fakeGcloud) mutateState(update func(*fakeGcloudState)) {
	state := f.readState()
	update(state)
	f.writeState(state)
}

func (f *fakeGcloud) clearLog() {
	_ = os.Remove(f.logPath())
}

func (f *fakeGcloud) log() string {
	data, err := os.ReadFile(f.logPath())
	if err != nil {
		return ""
	}
	return string(data)
}

func (f *fakeGcloud) run(t *testing.T, script string, args ...string) (string, int) {
	t.Helper()

	//nolint:gosec // the test runs apply.sh and its copied test copy.
	cmd := exec.CommandContext(t.Context(), script, args...)
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(f.dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE_GCLOUD_STATE="+filepath.Join(f.dir, "state"),
		"FAKE_GCLOUD_LOG="+f.logPath(),
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("run %s: %v", script, err)
	return "", -1
}

func applyScript(t *testing.T) string {
	t.Helper()

	path, err := filepath.Abs(applyPath)
	require.NoError(t, err)
	return path
}

func (f *fakeGcloud) apply(t *testing.T, script string) {
	t.Helper()

	out, code := f.run(t, script, "test-project", "alerts@example.com")
	require.Equal(t, 0, code, out)
}

func writeRetiredFile(t *testing.T, dir string, retired map[string][]string) {
	t.Helper()

	data, err := json.MarshalIndent(retired, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "retired.json"), data, 0o600))
}

func copyMonitoringDir(t *testing.T) string {
	t.Helper()

	dst := t.TempDir()
	for _, name := range []string{"apply.sh", "dashboard.json", "retired.json", "metrics", "policies"} {
		copyPath(t, name, filepath.Join(dst, name))
	}
	return dst
}

func copyPath(t *testing.T, src, dst string) {
	t.Helper()

	info, err := os.Stat(src)
	require.NoError(t, err)
	if info.IsDir() {
		require.NoError(t, os.MkdirAll(dst, info.Mode()))
		entries, err := os.ReadDir(src)
		require.NoError(t, err)
		for _, entry := range entries {
			copyPath(t, filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name()))
		}
		return
	}
	//nolint:gosec // the test copies the repo monitoring directory into a temp dir.
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	//nolint:gosec // the test copies the repo monitoring directory into a temp dir.
	require.NoError(t, os.WriteFile(dst, data, info.Mode()))
}

var writeCommands = []string{
	"services enable",
	"channels create",
	"dashboards create",
	"dashboards update",
	"dashboards delete",
	"metrics create",
	"metrics update",
	"metrics delete",
	"policies create",
	"policies update",
	"policies delete",
	"budgets update",
}

func assertNoWriteCommands(t *testing.T, logText string) {
	t.Helper()

	require.NotEmpty(t, logText)
	for _, command := range writeCommands {
		assert.NotContains(t, logText, command)
	}
}

func TestApplyScriptCheckReportsNoDriftAndNeverWrites(t *testing.T) {
	t.Parallel()

	f := newFakeGcloud(t)
	script := applyScript(t)
	f.apply(t, script)

	state := f.readState()
	storedMetrics := make(map[string]bool)
	for _, metric := range state.Metrics {
		storedMetrics[metric["name"].(string)] = true
	}
	for path, metric := range readDefinitions[logMetric](t, "metrics/*.json") {
		assert.True(t, storedMetrics[metric.Name], "metric %s (%s) was not applied", metric.Name, path)
	}
	storedPolicies := make(map[string]bool)
	for _, policy := range state.Policies {
		storedPolicies[policy["displayName"].(string)] = true
	}
	for path, policy := range readDefinitions[alertPolicy](t, "policies/*.json") {
		assert.True(t, storedPolicies[policy.DisplayName], "policy %s (%s) was not applied", policy.DisplayName, path)
	}

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 0, code, out)
	assert.Contains(t, out, "no drift")
	assertNoWriteCommands(t, f.log())
}

func TestApplyScriptCheckReportsMissingPolicy(t *testing.T) {
	t.Parallel()

	f := newFakeGcloud(t)
	script := applyScript(t)
	f.apply(t, script)

	f.mutateState(func(state *fakeGcloudState) {
		kept := make([]map[string]any, 0, len(state.Policies))
		for _, policy := range state.Policies {
			if policy["displayName"] != "Parlay Club — 5xx >= 3 in 5m" {
				kept = append(kept, policy)
			}
		}
		state.Policies = kept
	})

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "missing policy")
	assert.Contains(t, out, "Parlay Club — 5xx >= 3 in 5m")
	assertNoWriteCommands(t, f.log())
}

func TestApplyScriptCheckReportsChangedThreshold(t *testing.T) {
	t.Parallel()

	f := newFakeGcloud(t)
	script := applyScript(t)
	f.apply(t, script)

	f.mutateState(func(state *fakeGcloudState) {
		for _, policy := range state.Policies {
			if policy["displayName"] != "Parlay Club — HTTP 429s" {
				continue
			}
			conditions, ok := policy["conditions"].([]any)
			require.True(t, ok)
			require.Len(t, conditions, 1)
			condition, ok := conditions[0].(map[string]any)
			require.True(t, ok)
			threshold, ok := condition["conditionThreshold"].(map[string]any)
			require.True(t, ok)
			threshold["thresholdValue"] = 1.0
		}
	})

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "changed policy")
	assert.Contains(t, out, "Parlay Club — HTTP 429s")
	assert.Contains(t, out, "thresholdValue")
	assertNoWriteCommands(t, f.log())
}

func TestApplyScriptCheckReportsMissingNonzeroThreshold(t *testing.T) {
	t.Parallel()

	f := newFakeGcloud(t)
	script := applyScript(t)
	f.apply(t, script)

	f.mutateState(func(state *fakeGcloudState) {
		for _, policy := range state.Policies {
			if policy["displayName"] != "Parlay Club — HTTP 429s" {
				continue
			}
			conditions, ok := policy["conditions"].([]any)
			require.True(t, ok)
			require.Len(t, conditions, 1)
			condition, ok := conditions[0].(map[string]any)
			require.True(t, ok)
			threshold, ok := condition["conditionThreshold"].(map[string]any)
			require.True(t, ok)
			delete(threshold, "thresholdValue")
		}
	})

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "changed policy")
	assert.Contains(t, out, "Parlay Club — HTTP 429s")
	assert.Contains(t, out, "thresholdValue")
	assertNoWriteCommands(t, f.log())
}

func TestApplyScriptCheckReportsUnknownItems(t *testing.T) {
	t.Parallel()

	f := newFakeGcloud(t)
	script := applyScript(t)
	f.apply(t, script)

	f.mutateState(func(state *fakeGcloudState) {
		state.Metrics = append(state.Metrics, map[string]any{
			"name":   "parlay_old_metric",
			"filter": "severity>=ERROR",
		})
		state.Policies = append(state.Policies, map[string]any{
			"name":        "projects/test-project/alertPolicies/999",
			"displayName": "Parlay Club — Old Policy",
		})
	})

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "unknown metric parlay_old_metric")
	assert.Contains(t, out, "unknown policy Parlay Club — Old Policy")
	assertNoWriteCommands(t, f.log())
}

func TestApplyScriptDeletesOnlyRetiredNames(t *testing.T) {
	t.Parallel()

	dir := copyMonitoringDir(t)
	writeRetiredFile(t, dir, map[string][]string{
		"metrics":    {"parlay_old_metric"},
		"policies":   {"Parlay Club — Old Policy"},
		"dashboards": {"Parlay Club — Old Dashboard"},
	})
	script := filepath.Join(dir, "apply.sh")

	f := newFakeGcloud(t)
	f.mutateState(func(state *fakeGcloudState) {
		state.Metrics = append(state.Metrics,
			map[string]any{"name": "parlay_old_metric", "filter": "old"},
			map[string]any{"name": "parlay_old_metric_extra", "filter": "keep"},
		)
		state.Policies = append(
			state.Policies,
			map[string]any{"name": "projects/test-project/alertPolicies/90", "displayName": "Parlay Club — Old Policy"},
			map[string]any{
				"name":        "projects/test-project/alertPolicies/91",
				"displayName": "Parlay Club — Old Policy Extra",
			},
		)
		state.Dashboards = append(
			state.Dashboards,
			map[string]any{"name": "projects/test-project/dashboards/90", "displayName": "Parlay Club — Old Dashboard"},
			map[string]any{
				"name":        "projects/test-project/dashboards/91",
				"displayName": "Parlay Club — Old Dashboard Extra",
			},
		)
	})

	f.apply(t, script)

	state := f.readState()
	metricNames := make(map[string]bool)
	for _, metric := range state.Metrics {
		metricNames[metric["name"].(string)] = true
	}
	assert.False(t, metricNames["parlay_old_metric"])
	assert.True(t, metricNames["parlay_old_metric_extra"])

	policyNames := make(map[string]bool)
	for _, policy := range state.Policies {
		policyNames[policy["displayName"].(string)] = true
	}
	assert.False(t, policyNames["Parlay Club — Old Policy"])
	assert.True(t, policyNames["Parlay Club — Old Policy Extra"])

	dashboardNames := make(map[string]bool)
	for _, dashboard := range state.Dashboards {
		dashboardNames[dashboard["displayName"].(string)] = true
	}
	assert.False(t, dashboardNames["Parlay Club — Old Dashboard"])
	assert.True(t, dashboardNames["Parlay Club — Old Dashboard Extra"])

	logText := f.log()
	assert.Contains(t, logText, "metrics delete parlay_old_metric")
	assert.Contains(t, logText, "policies delete projects/test-project/alertPolicies/90")
	assert.Contains(t, logText, "dashboards delete projects/test-project/dashboards/90")
	assert.NotContains(t, logText, "delete parlay_old_metric_extra")
	assert.NotContains(t, logText, "delete projects/test-project/alertPolicies/91")
	assert.NotContains(t, logText, "delete projects/test-project/dashboards/91")
}

func TestApplyScriptCheckReportsRetiredItemStillLive(t *testing.T) {
	t.Parallel()

	dir := copyMonitoringDir(t)
	writeRetiredFile(t, dir, map[string][]string{
		"metrics": {"parlay_old_metric"},
	})
	script := filepath.Join(dir, "apply.sh")

	f := newFakeGcloud(t)
	f.apply(t, script)
	f.mutateState(func(state *fakeGcloudState) {
		state.Metrics = append(state.Metrics, map[string]any{
			"name":   "parlay_old_metric",
			"filter": "old",
		})
	})

	f.clearLog()
	out, code := f.run(t, script, "--check", "test-project", "alerts@example.com")
	require.Equal(t, 1, code, out)
	assert.Contains(t, out, "retired metric parlay_old_metric is still live")
	assertNoWriteCommands(t, f.log())
}
