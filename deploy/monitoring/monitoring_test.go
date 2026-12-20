package monitoring_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	dashboardPath          = "dashboard.json"
	applyPath              = "apply.sh"
	clientMetricName       = "parlay_client_interaction_ms"
	clientMetricType       = "logging.googleapis.com/user/" + clientMetricName
	clientMetricBlock      = `cat >"${TMP_DIR}/metric-client-interaction.json" <<JSON`
	evalFailureMetricName  = "parlay_eval_snapshot_failures"
	evalFailureMetricType  = "logging.googleapis.com/user/" + evalFailureMetricName
	evalFailureMetricBlock = `cat >"${TMP_DIR}/metric-eval-snapshot-failures.json" <<JSON`
	http429PolicyBlock     = `cat >"${TMP_DIR}/policy-http-429.json" <<JSON`
	evalFailurePolicyBlock = `cat >"${TMP_DIR}/policy-eval-snapshot-failures.json" <<JSON`
	heredocEnd             = "JSON"
)

// logMetric is the part of a Cloud Logging metric definition these tests check.
// Only the fields the client interaction metric must carry are modeled.
type logMetric struct {
	Name             string `json:"name"`
	Filter           string `json:"filter"`
	MetricDescriptor struct {
		MetricKind string `json:"metricKind"`
		ValueType  string `json:"valueType"`
		Unit       string `json:"unit"`
		Labels     []struct {
			Key         string `json:"key"`
			ValueType   string `json:"valueType"`
			Description string `json:"description"`
		} `json:"labels"`
	} `json:"metricDescriptor"`
	ValueExtractor  string            `json:"valueExtractor"`
	LabelExtractors map[string]string `json:"labelExtractors"`
	BucketOptions   struct {
		ExponentialBuckets struct {
			NumFiniteBuckets int     `json:"numFiniteBuckets"`
			GrowthFactor     float64 `json:"growthFactor"`
			Scale            float64 `json:"scale"`
		} `json:"exponentialBuckets"`
	} `json:"bucketOptions"`
}

// alertPolicy is the part of a Cloud Monitoring alert policy these tests check.
type alertPolicy struct {
	DisplayName string `json:"displayName"`
	Combiner    string `json:"combiner"`
	Enabled     bool   `json:"enabled"`
	Conditions  []struct {
		DisplayName        string `json:"displayName"`
		ConditionThreshold struct {
			Filter       string `json:"filter"`
			Aggregations []struct {
				AlignmentPeriod    string `json:"alignmentPeriod"`
				PerSeriesAligner   string `json:"perSeriesAligner"`
				CrossSeriesReducer string `json:"crossSeriesReducer"`
			} `json:"aggregations"`
			Comparison     string  `json:"comparison"`
			ThresholdValue float64 `json:"thresholdValue"`
			Duration       string  `json:"duration"`
			Trigger        struct {
				Count int `json:"count"`
			} `json:"trigger"`
		} `json:"conditionThreshold"`
	} `json:"conditions"`
}

// monitoringDashboard is the part of the dashboard manifest these tests check.
type monitoringDashboard struct {
	DisplayName string `json:"displayName"`
	GridLayout  struct {
		Widgets []dashboardWidget `json:"widgets"`
	} `json:"gridLayout"`
}

type dashboardWidget struct {
	Title   string `json:"title"`
	XYChart struct {
		DataSets []struct {
			LegendTemplate  string `json:"legendTemplate"`
			TimeSeriesQuery struct {
				PrometheusQuery  string `json:"prometheusQuery"`
				TimeSeriesFilter struct {
					Filter      string `json:"filter"`
					Aggregation struct {
						PerSeriesAligner string   `json:"perSeriesAligner"`
						GroupByFields    []string `json:"groupByFields"`
					} `json:"aggregation"`
				} `json:"timeSeriesFilter"`
			} `json:"timeSeriesQuery"`
		} `json:"dataSets"`
		Thresholds []struct {
			Label string  `json:"label"`
			Value float64 `json:"value"`
		} `json:"thresholds"`
		YAxis struct {
			Label string `json:"label"`
		} `json:"yAxis"`
	} `json:"xyChart"`
}

func TestClientInteractionMetricDefinition(t *testing.T) {
	t.Parallel()

	metric := readClientMetric(t)

	assert.Equal(t, clientMetricName, metric.Name)
	assert.Equal(t, "DELTA", metric.MetricDescriptor.MetricKind)
	assert.Equal(t, "DISTRIBUTION", metric.MetricDescriptor.ValueType)
	assert.Equal(t, "ms", metric.MetricDescriptor.Unit)
	assert.Contains(t, metric.Filter, `jsonPayload.message="client timing"`)
	assert.Contains(t, metric.Filter, "jsonPayload.duration_ms:*")
	assert.Contains(t, metric.Filter, `resource.labels.service_name="${SERVICE}"`)
	// The beacon's own HTTP request logs at Debug as route "/client-timing";
	// its Cloud Run latency is the beacon call, not the tap.
	assert.NotContains(t, metric.Filter, "request_latencies")
	assert.NotContains(t, metric.Filter, "/client-timing")
	assert.Equal(t, "EXTRACT(jsonPayload.duration_ms)", metric.ValueExtractor)
	assert.Equal(t, map[string]string{
		"kind":  "EXTRACT(jsonPayload.kind)",
		"route": "EXTRACT(jsonPayload.route)",
		"basis": "EXTRACT(jsonPayload.basis)",
	}, metric.LabelExtractors)

	keys := make([]string, 0, len(metric.MetricDescriptor.Labels))
	for _, label := range metric.MetricDescriptor.Labels {
		assert.Equal(t, "STRING", label.ValueType, label.Key)
		assert.NotEmpty(t, label.Description, label.Key)
		keys = append(keys, label.Key)
	}
	assert.ElementsMatch(t, []string{"kind", "route", "basis"}, keys)

	assert.Equal(t, 64, metric.BucketOptions.ExponentialBuckets.NumFiniteBuckets)
	assert.InDelta(t, 1.2, metric.BucketOptions.ExponentialBuckets.GrowthFactor, 0.0001)
	assert.InDelta(t, 1.0, metric.BucketOptions.ExponentialBuckets.Scale, 0.0001)
}

func TestDashboardHasClientTapPercentilePanels(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	assert.NotEmpty(t, dashboard.DisplayName)

	aligners := make(map[string]bool)
	for _, widget := range dashboard.GridLayout.Widgets {
		if !strings.HasPrefix(widget.Title, "Client Tap Latency") {
			continue
		}
		require.Len(t, widget.XYChart.DataSets, 1, widget.Title)
		dataSet := widget.XYChart.DataSets[0]

		filter := dataSet.TimeSeriesQuery.TimeSeriesFilter.Filter
		assert.Contains(t, filter, clientMetricType, widget.Title)
		assert.Contains(t, filter, `resource.type="cloud_run_revision"`, widget.Title)
		assert.ElementsMatch(
			t,
			[]string{"metric.label.kind", "metric.label.route", "metric.label.basis"},
			dataSet.TimeSeriesQuery.TimeSeriesFilter.Aggregation.GroupByFields,
			widget.Title,
		)
		assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.route}", widget.Title)
		assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.kind}", widget.Title)
		assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.basis}", widget.Title)
		assert.Equal(t, "ms", widget.XYChart.YAxis.Label, widget.Title)

		aligners[dataSet.TimeSeriesQuery.TimeSeriesFilter.Aggregation.PerSeriesAligner] = true
	}

	assert.Equal(t, map[string]bool{
		"ALIGN_PERCENTILE_50": true,
		"ALIGN_PERCENTILE_95": true,
	}, aligners)
}

func TestApplyScriptAppliesClientInteractionMetric(t *testing.T) {
	t.Parallel()

	script := string(readFile(t, applyPath))
	assert.Contains(
		t,
		script,
		`apply_log_metric_file "`+clientMetricName+`" "${TMP_DIR}/metric-client-interaction.json"`,
	)
}

func TestDashboardHasCreditBurnDownPanels(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	byTitle := make(map[string]dashboardWidget, len(dashboard.GridLayout.Widgets))
	for _, widget := range dashboard.GridLayout.Widgets {
		byTitle[widget.Title] = widget
	}

	// The old combined panel used ALIGN_MEAN on a DELTA/DISTRIBUTION metric,
	// which Cloud Monitoring rejects with 400 INVALID_ARGUMENT.
	assert.NotContains(t, byTitle, "Paid API Credits Remaining & 3rd-Party Errors")

	cases := []struct {
		title      string
		provider   string
		thresholds []float64
	}{
		{title: "Parlay API Credits Remaining", provider: `provider="parlay"`, thresholds: []float64{150, 50}},
		{title: "The Odds API Credits Remaining", provider: `provider="odds"`, thresholds: []float64{40, 25}},
	}
	for _, tc := range cases {
		widget, ok := byTitle[tc.title]
		require.True(t, ok, "missing widget %q", tc.title)
		require.Len(t, widget.XYChart.DataSets, 1, tc.title)

		query := widget.XYChart.DataSets[0].TimeSeriesQuery.PrometheusQuery
		assert.Contains(t, query, "parlay_odds_credits_remaining_sum", tc.title)
		assert.Contains(t, query, "parlay_odds_credits_remaining_count", tc.title)
		assert.Contains(t, query, tc.provider, tc.title)
		assert.Contains(t, query, "last_over_time", tc.title)

		values := make([]float64, 0, len(widget.XYChart.Thresholds))
		for _, th := range widget.XYChart.Thresholds {
			values = append(values, th.Value)
		}
		assert.ElementsMatch(t, tc.thresholds, values, tc.title)
	}
}

func TestApplyScriptDefinesCreditAlerts(t *testing.T) {
	t.Parallel()

	script := string(readFile(t, applyPath))
	assert.Contains(
		t,
		script,
		`apply_log_metric_file "parlay_credit_floor_hits" "${TMP_DIR}/metric-credit-floor-hits.json"`,
	)
	assert.Contains(t, script, "odds lines paused below credit floor")
	assert.Contains(t, script, "odds props paused below credit floor")
	assert.Contains(t, script, "odds enrich paused below credit floor")
	assert.Contains(t, script, "fallback props paused below credit floor")
	assert.Contains(t, script, `apply_policy "Parlay Club — Paid API Credits Low"`)
	assert.Contains(t, script, `apply_policy "Parlay Club — Credit Floor Hit"`)
}

func TestEvalSnapshotFailureMetricAndAlerts(t *testing.T) {
	t.Parallel()

	script := string(readFile(t, applyPath))

	metric := readJSONHeredoc[logMetric](t, script, evalFailureMetricBlock)
	assert.Equal(t, evalFailureMetricName, metric.Name)
	assert.Equal(t, "DELTA", metric.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", metric.MetricDescriptor.ValueType)
	assert.Contains(t, metric.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, metric.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, metric.Filter, `jsonPayload.message="eval snapshot refresh failed"`)
	assert.Contains(
		t,
		script,
		`apply_log_metric_file "`+evalFailureMetricName+`" "${TMP_DIR}/metric-eval-snapshot-failures.json"`,
	)

	http429 := readJSONHeredoc[alertPolicy](t, script, http429PolicyBlock)
	assert.Equal(t, "Parlay Club — HTTP 429s", http429.DisplayName)
	assert.True(t, http429.Enabled)
	require.Len(t, http429.Conditions, 1)
	cond429 := http429.Conditions[0].ConditionThreshold
	assert.Contains(t, cond429.Filter, `metric.type="run.googleapis.com/request_count"`)
	assert.Contains(t, cond429.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, cond429.Filter, `resource.label.service_name="${SERVICE}"`)
	assert.Contains(t, cond429.Filter, `metric.label.response_code="429"`)
	assert.NotContains(t, cond429.Filter, `response_code_class="4xx"`)
	require.Len(t, cond429.Aggregations, 1)
	assert.Equal(t, "300s", cond429.Aggregations[0].AlignmentPeriod)
	assert.Equal(t, "ALIGN_SUM", cond429.Aggregations[0].PerSeriesAligner)
	assert.Equal(t, "REDUCE_SUM", cond429.Aggregations[0].CrossSeriesReducer)
	assert.Equal(t, "COMPARISON_GT", cond429.Comparison)
	assert.InDelta(t, 0, cond429.ThresholdValue, 0.0001)
	assert.Equal(t, "0s", cond429.Duration)
	assert.Equal(t, 1, cond429.Trigger.Count)
	assert.Contains(t, script, `apply_policy "Parlay Club — HTTP 429s" "${TMP_DIR}/policy-http-429.json"`)

	evalPolicy := readJSONHeredoc[alertPolicy](t, script, evalFailurePolicyBlock)
	assert.Equal(t, "Parlay Club — Eval Snapshot Failures", evalPolicy.DisplayName)
	assert.True(t, evalPolicy.Enabled)
	require.Len(t, evalPolicy.Conditions, 1)
	condEval := evalPolicy.Conditions[0].ConditionThreshold
	assert.Contains(t, condEval.Filter, `metric.type="`+evalFailureMetricType+`"`)
	assert.Contains(t, condEval.Filter, `resource.type="cloud_run_revision"`)
	require.Len(t, condEval.Aggregations, 1)
	assert.Equal(t, "900s", condEval.Aggregations[0].AlignmentPeriod)
	assert.Equal(t, "ALIGN_SUM", condEval.Aggregations[0].PerSeriesAligner)
	assert.Equal(t, "REDUCE_SUM", condEval.Aggregations[0].CrossSeriesReducer)
	assert.Equal(t, "COMPARISON_GT", condEval.Comparison)
	assert.InDelta(t, 1, condEval.ThresholdValue, 0.0001)
	assert.Equal(t, "0s", condEval.Duration)
	assert.Equal(t, 1, condEval.Trigger.Count)
	assert.Contains(
		t,
		script,
		`apply_policy "Parlay Club — Eval Snapshot Failures" "${TMP_DIR}/policy-eval-snapshot-failures.json"`,
	)
}

// readClientMetric extracts the metric JSON straight out of apply.sh, so the
// test checks the definition deploy actually applies instead of a copy.
func readClientMetric(t *testing.T) logMetric {
	t.Helper()

	return readJSONHeredoc[logMetric](t, string(readFile(t, applyPath)), clientMetricBlock)
}

func readJSONHeredoc[T any](t *testing.T, script, header string) T {
	t.Helper()

	block, ok := heredocJSONBlock(script, header)
	require.True(t, ok, "apply.sh must define %s in a JSON heredoc", header)

	var out T
	require.NoError(t, json.Unmarshal([]byte(block), &out))
	return out
}

func heredocJSONBlock(script, header string) (string, bool) {
	lines := strings.Split(script, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != header {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == heredocEnd {
				return strings.Join(lines[i+1:j], "\n"), true
			}
		}
		return "", false
	}
	return "", false
}

func readDashboard(t *testing.T) monitoringDashboard {
	t.Helper()

	var dashboard monitoringDashboard
	require.NoError(t, json.Unmarshal(readFile(t, dashboardPath), &dashboard))
	return dashboard
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()

	//nolint:gosec // the test reads a manifest committed beside it.
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	return data
}
