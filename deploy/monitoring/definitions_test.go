package monitoring_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const runbookLink = "https://github.com/kalverra/parlay-club/blob/main/docs/runbooks/deploy.md#monitoring-and-alerts"

var platformMetrics = map[string]bool{
	"run.googleapis.com/request_count":                    true,
	"run.googleapis.com/container/memory/utilizations":    true,
	"run.googleapis.com/container/cpu/utilizations":       true,
	"run.googleapis.com/container/startup_latencies":      true,
	"run.googleapis.com/container/instance_count":         true,
	"run.googleapis.com/container/billable_instance_time": true,
	"storage.googleapis.com/storage/total_bytes":          true,
	"storage.googleapis.com/api/request_count":            true,
}

func TestMonitoringDefinitionsAreWellFormed(t *testing.T) {
	t.Parallel()

	metricNames := make(map[string]bool)
	metrics := readDefinitions[logMetric](t, "metrics/*.json")
	require.NotEmpty(t, metrics)
	for path, metric := range metrics {
		assert.NotEmpty(t, metric.Name, path)
		assert.True(t, strings.HasPrefix(metric.Name, "parlay_"), path)
		assert.False(t, metricNames[metric.Name], "duplicate metric %s", metric.Name)
		metricNames[metric.Name] = true
		assert.Contains(t, metric.Filter, `resource.type="cloud_run_revision"`, path)
		assert.Contains(t, metric.Filter, `resource.labels.service_name="${SERVICE}"`, path)
		assertPlaceholders(t, path)
	}

	policyCount := 0
	policies := readDefinitions[alertPolicy](t, "policies/*.json")
	require.NotEmpty(t, policies)
	for path, policy := range policies {
		policyCount++
		assert.NotEmpty(t, policy.DisplayName, path)
		assert.True(t, policy.Enabled, path)
		assert.Equal(t, []string{"${CHANNEL_NAME}"}, policy.NotificationChannels, path)
		assertPlaceholders(t, path)

		assert.Equal(t, "text/markdown", policy.Documentation.MimeType, path)
		lines := strings.Split(policy.Documentation.Content, "\n")
		require.Len(t, lines, 3, "%s documentation must have three lines", path)
		for i, line := range lines {
			assert.NotEmpty(t, strings.TrimSpace(line), "%s documentation line %d", path, i+1)
		}
		assert.Contains(t, lines[0], "Means:", path)
		assert.Contains(t, lines[1], "Look:", path)
		assert.Contains(t, lines[2], "Runbook:", path)
		assert.Contains(t, lines[2], runbookLink, path)
		assert.Equal(t, "1800s", policy.AlertStrategy.AutoClose, path)

		require.NotEmpty(t, policy.Conditions, path)
		for _, cond := range policy.Conditions {
			conditions := []string{
				cond.ConditionThreshold.Filter,
				cond.ConditionPrometheusQueryLanguage.Query,
			}
			for _, query := range conditions {
				assert.NotRegexp(t, `increase\s*\(`, query, path)
			}

			if filter := cond.ConditionThreshold.Filter; filter != "" {
				match := metricTypeRe.FindStringSubmatch(filter)
				require.Len(t, match, 2, "%s condition filter has no metric type", path)
				metricType := match[1]
				switch {
				case strings.HasPrefix(metricType, "logging.googleapis.com/user/"):
					name := strings.TrimPrefix(metricType, "logging.googleapis.com/user/")
					assert.True(t, metricNames[name], "%s reads undefined metric %s", path, name)
				default:
					assert.True(t, platformMetrics[metricType], "%s reads unknown platform metric %s", path, metricType)
				}
				continue
			}

			query := cond.ConditionPrometheusQueryLanguage.Query
			require.NotEmpty(t, query, "%s condition has no query", path)
			matches := prometheusMetricRe.FindAllStringSubmatch(query, -1)
			require.NotEmpty(t, matches, "%s PromQL reads no log metric", path)
			for _, match := range matches {
				name := match[1]
				for _, suffix := range []string{"_sum", "_count", "_bucket"} {
					name = strings.TrimSuffix(name, suffix)
				}
				assert.True(t, metricNames[name], "%s reads undefined metric %s", path, name)
			}
		}
	}
	assert.Equal(t, 11, policyCount)
}

var (
	metricTypeRe       = regexp.MustCompile(`metric\.type="([^"]+)"`)
	prometheusMetricRe = regexp.MustCompile(`logging_googleapis_com:user_([a-zA-Z0-9_]+)`)
	placeholderRe      = regexp.MustCompile(`\$\{[^}]+\}`)
)

func TestAlertPolicyCountsMatchReplayTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		path           string
		displayName    string
		metricType     string
		filterFragment string
		alignment      string
		threshold      float64
	}{
		{
			name:        "slow requests",
			path:        "policies/slow-requests.json",
			displayName: "Parlay Club — Slow requests",
			metricType:  "logging.googleapis.com/user/parlay_slow_requests",
			alignment:   "300s",
			threshold:   2,
		},
		{
			name:           "HTTP 429s",
			path:           http429PolicyPath,
			displayName:    "Parlay Club — HTTP 429s",
			metricType:     "run.googleapis.com/request_count",
			filterFragment: `metric.label.response_code="429"`,
			alignment:      "300s",
			threshold:      2,
		},
		{
			name:           "5xx",
			path:           "policies/5xx.json",
			displayName:    "Parlay Club — 5xx >= 3 in 5m",
			metricType:     "run.googleapis.com/request_count",
			filterFragment: `metric.label.response_code_class="5xx"`,
			alignment:      "300s",
			threshold:      2,
		},
		{
			name:        "failed starts",
			path:        "policies/failed-starts.json",
			displayName: "Parlay Club — Failed starts",
			metricType:  "logging.googleapis.com/user/parlay_failed_starts",
			alignment:   "900s",
			threshold:   0,
		},
		{
			name:        "backup trouble",
			path:        "policies/backup-trouble.json",
			displayName: "Parlay Club — Backup trouble",
			metricType:  "logging.googleapis.com/user/parlay_backup_trouble",
			alignment:   "900s",
			threshold:   0,
		},
		{
			name:        "refresh failures",
			path:        "policies/refresh.json",
			displayName: "Parlay Club — Refresh failures",
			metricType:  "logging.googleapis.com/user/parlay_refresh_failures",
			alignment:   "900s",
			threshold:   4,
		},
		{
			name:        "prefill failed",
			path:        "policies/prefill-failures.json",
			displayName: "Parlay Club — Prefill failed",
			metricType:  "logging.googleapis.com/user/parlay_prefill_failures",
			alignment:   "900s",
			threshold:   0,
		},
		{
			name:        "eval snapshot failures",
			path:        evalFailurePolicyPath,
			displayName: "Parlay Club — Eval Snapshot Failures",
			metricType:  "logging.googleapis.com/user/parlay_eval_snapshot_failures",
			alignment:   "900s",
			threshold:   4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			policy := readDefinition[alertPolicy](t, tc.path)
			assert.Equal(t, tc.displayName, policy.DisplayName)
			assert.True(t, policy.Enabled)
			require.Len(t, policy.Conditions, 1)
			cond := policy.Conditions[0].ConditionThreshold
			assert.Contains(t, cond.Filter, `metric.type="`+tc.metricType+`"`)
			if tc.filterFragment != "" {
				assert.Contains(t, cond.Filter, tc.filterFragment)
				assert.Contains(t, cond.Filter, `resource.label.service_name="${SERVICE}"`)
			}
			require.Len(t, cond.Aggregations, 1)
			assert.Equal(t, tc.alignment, cond.Aggregations[0].AlignmentPeriod)
			assert.Equal(t, "ALIGN_SUM", cond.Aggregations[0].PerSeriesAligner)
			assert.Equal(t, "REDUCE_SUM", cond.Aggregations[0].CrossSeriesReducer)
			assert.Equal(t, "COMPARISON_GT", cond.Comparison)
			assert.InDelta(t, tc.threshold, cond.ThresholdValue, 0.0001)
			assert.Equal(t, "0s", cond.Duration)
			assert.Equal(t, 1, cond.Trigger.Count)
		})
	}
}

func TestUnchangedAlertPoliciesKeepTheirRules(t *testing.T) {
	t.Parallel()

	memory := readDefinition[alertPolicy](t, "policies/memory.json")
	assert.Equal(t, "Parlay Club — Memory > 70%", memory.DisplayName)
	require.Len(t, memory.Conditions, 1)
	require.Len(t, memory.Conditions[0].ConditionThreshold.Aggregations, 1)
	memoryCond := memory.Conditions[0].ConditionThreshold
	assert.Equal(t, "60s", memoryCond.Aggregations[0].AlignmentPeriod)
	assert.Equal(t, "ALIGN_PERCENTILE_95", memoryCond.Aggregations[0].PerSeriesAligner)
	assert.Equal(t, "REDUCE_MAX", memoryCond.Aggregations[0].CrossSeriesReducer)
	assert.InDelta(t, 0.7, memoryCond.ThresholdValue, 0.0001)
	assert.Equal(t, "300s", memoryCond.Duration)

	creditsLow := readDefinition[alertPolicy](t, "policies/credits-low.json")
	assert.Equal(t, "Parlay Club — Paid API Credits Low", creditsLow.DisplayName)
	require.Len(t, creditsLow.Conditions, 1)
	query := creditsLow.Conditions[0].ConditionPrometheusQueryLanguage.Query
	assert.Contains(t, query, `provider="parlay"`)
	assert.Contains(t, query, `provider="odds"`)
	assert.Contains(t, query, ") < 200)")
	assert.Contains(t, query, ") < 60)")

	creditFloor := readDefinition[alertPolicy](t, "policies/credit-floor.json")
	assert.Equal(t, "Parlay Club — Credit Floor Hit", creditFloor.DisplayName)
	require.Len(t, creditFloor.Conditions, 1)
	floorCond := creditFloor.Conditions[0].ConditionThreshold
	assert.Contains(t, floorCond.Filter, `parlay_credit_floor_hits`)
	assert.Equal(t, "900s", floorCond.Aggregations[0].AlignmentPeriod)
	assert.InDelta(t, 0, floorCond.ThresholdValue, 0.0001)
}

func TestNewAlertMetricFilters(t *testing.T) {
	t.Parallel()

	slow := readDefinition[logMetric](t, "metrics/slow-requests.json")
	assert.Equal(t, "parlay_slow_requests", slow.Name)
	assert.Equal(t, "DELTA", slow.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", slow.MetricDescriptor.ValueType)
	assert.Contains(t, slow.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, slow.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, slow.Filter, `httpRequest.latency>="10s"`)
	assert.Contains(t, slow.Filter, `NOT (httpRequest.requestUrl:"/events" OR httpRequest.requestUrl:"/internal/")`)

	failedStarts := readDefinition[logMetric](t, "metrics/failed-starts.json")
	assert.Equal(t, "parlay_failed_starts", failedStarts.Name)
	assert.Equal(t, "DELTA", failedStarts.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", failedStarts.MetricDescriptor.ValueType)
	assert.Contains(t, failedStarts.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, failedStarts.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, failedStarts.Filter, `textPayload:"Container called exit(1)"`)

	backup := readDefinition[logMetric](t, "metrics/backup-trouble.json")
	assert.Equal(t, "parlay_backup_trouble", backup.Name)
	assert.Equal(t, "DELTA", backup.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", backup.MetricDescriptor.ValueType)
	assert.Contains(t, backup.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, backup.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, backup.Filter, `textPayload:"level=ERROR"`)
	assert.Contains(t, backup.Filter, `jsonPayload.message:"writer lease lost"`)

	prefill := readDefinition[logMetric](t, "metrics/prefill-failures.json")
	assert.Equal(t, "parlay_prefill_failures", prefill.Name)
	assert.Equal(t, "DELTA", prefill.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", prefill.MetricDescriptor.ValueType)
	assert.Contains(t, prefill.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, prefill.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, prefill.Filter, `jsonPayload.message="game-day prefill failed"`)
	assert.Contains(t, prefill.Filter, `jsonPayload.message="prefill: run"`)

	refresh := readDefinition[logMetric](t, "metrics/refresh-failures.json")
	assert.Contains(t, refresh.Filter, `jsonPayload.message="refresh failed"`)
	assert.NotContains(t, refresh.Filter, "game-day prefill partial failure")
}

func TestDashboardReferencesDefinedMetrics(t *testing.T) {
	t.Parallel()

	metricNames := make(map[string]bool)
	for _, metric := range readDefinitions[logMetric](t, "metrics/*.json") {
		metricNames[metric.Name] = true
	}

	platformPromQL := map[string]bool{
		"run_googleapis_com:request_count": platformMetrics["run.googleapis.com/request_count"],
	}
	logFilterRe := regexp.MustCompile(`logging\.googleapis\.com/user/([a-zA-Z0-9_]+)`)
	logPromQLRe := regexp.MustCompile(`logging_googleapis_com:user_([a-zA-Z0-9_]+)`)
	platformPromQLRe := regexp.MustCompile(`([a-z0-9_]+_googleapis_com:[a-zA-Z0-9_]+)`)

	dashboard := readDashboard(t)
	for _, widget := range dashboardWidgets(dashboard) {
		for _, dataSet := range widget.XYChart.DataSets {
			filter := dataSet.TimeSeriesQuery.TimeSeriesFilter.Filter
			for _, match := range logFilterRe.FindAllStringSubmatch(filter, -1) {
				assert.True(t, metricNames[match[1]], "%s reads undefined metric %s", widget.Title, match[1])
			}
			for _, match := range metricTypeRe.FindAllStringSubmatch(filter, -1) {
				if strings.HasPrefix(match[1], "logging.googleapis.com/user/") {
					continue
				}
				assert.True(t, platformMetrics[match[1]], "%s reads unknown platform metric %s", widget.Title, match[1])
			}

			query := dataSet.TimeSeriesQuery.PrometheusQuery
			for _, match := range logPromQLRe.FindAllStringSubmatch(query, -1) {
				name := match[1]
				for _, suffix := range []string{"_sum", "_count", "_bucket"} {
					name = strings.TrimSuffix(name, suffix)
				}
				assert.True(t, metricNames[name], "%s reads undefined metric %s", widget.Title, name)
			}
			for _, match := range platformPromQLRe.FindAllStringSubmatch(query, -1) {
				if strings.HasPrefix(match[1], "logging_googleapis_com:") {
					continue
				}
				assert.True(t, platformPromQL[match[1]], "%s reads unknown platform metric %s", widget.Title, match[1])
			}
		}
		for _, dataSet := range widget.TimeSeriesTable.DataSets {
			query := dataSet.TimeSeriesQuery.PrometheusQuery
			for _, match := range logPromQLRe.FindAllStringSubmatch(query, -1) {
				name := match[1]
				for _, suffix := range []string{"_sum", "_count", "_bucket"} {
					name = strings.TrimSuffix(name, suffix)
				}
				assert.True(t, metricNames[name], "%s reads undefined metric %s", widget.Title, name)
			}
		}
	}
}

func TestMetricFilterMessagesExistInCode(t *testing.T) {
	t.Parallel()

	var source strings.Builder
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			//nolint:gosec // walking fixed repository source directories in a test.
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			source.Write(data)
			source.WriteByte('\n')
			return nil
		})
		require.NoError(t, err)
	}
	code := source.String()

	directMessageRe := regexp.MustCompile(`jsonPayload\.message(?:=|:)"([^"]+)"`)
	regexMessageRe := regexp.MustCompile(`jsonPayload\.message=~"([^"]+)"`)

	files, err := filepath.Glob("metrics/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, path := range files {
		metric := readDefinition[logMetric](t, path)
		for _, match := range directMessageRe.FindAllStringSubmatch(metric.Filter, -1) {
			assert.Contains(t, code, match[1], "%s names message %q", path, match[1])
		}
		for _, match := range regexMessageRe.FindAllStringSubmatch(metric.Filter, -1) {
			needle := strings.Trim(match[1], "^$")
			assert.Contains(t, code, needle, "%s names message pattern %q", path, needle)
		}
	}
}

func assertPlaceholders(t *testing.T, path string) {
	t.Helper()

	//nolint:gosec // the test reads a manifest committed beside it.
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, match := range placeholderRe.FindAllString(string(data), -1) {
		assert.Contains(t, []string{"${SERVICE}", "${CHANNEL_NAME}"}, match, path)
	}
}

func readDefinitions[T any](t *testing.T, pattern string) map[string]T {
	t.Helper()

	files, err := filepath.Glob(pattern)
	require.NoError(t, err)
	require.NotEmpty(t, files, pattern)
	out := make(map[string]T, len(files))
	for _, path := range files {
		out[path] = readDefinition[T](t, path)
	}
	return out
}
