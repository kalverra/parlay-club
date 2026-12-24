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
	dashboardPath         = "dashboard.json"
	applyPath             = "apply.sh"
	clientMetricName      = "parlay_client_interaction_ms"
	clientMetricPath      = "metrics/client-interaction.json"
	evalFailureMetricName = "parlay_eval_snapshot_failures"
	evalFailureMetricType = "logging.googleapis.com/user/" + evalFailureMetricName
	evalFailureMetricPath = "metrics/eval-snapshot-failures.json"
	http429PolicyPath     = "policies/http-429.json"
	evalFailurePolicyPath = "policies/eval-snapshot-failures.json"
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
	DisplayName   string `json:"displayName"`
	Combiner      string `json:"combiner"`
	Enabled       bool   `json:"enabled"`
	Documentation struct {
		Content  string `json:"content"`
		MimeType string `json:"mimeType"`
	} `json:"documentation"`
	AlertStrategy struct {
		AutoClose string `json:"autoClose"`
	} `json:"alertStrategy"`
	NotificationChannels []string `json:"notificationChannels"`
	Conditions           []struct {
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
		ConditionPrometheusQueryLanguage struct {
			Query              string `json:"query"`
			Duration           string `json:"duration"`
			EvaluationInterval string `json:"evaluationInterval"`
		} `json:"conditionPrometheusQueryLanguage"`
	} `json:"conditions"`
}

// monitoringDashboard is the part of the dashboard manifest these tests check.
type monitoringDashboard struct {
	DisplayName  string `json:"displayName"`
	MosaicLayout struct {
		Columns int             `json:"columns"`
		Tiles   []dashboardTile `json:"tiles"`
	} `json:"mosaicLayout"`
	GridLayout struct {
		Widgets []dashboardWidget `json:"widgets"`
	} `json:"gridLayout"`
}

type dashboardTile struct {
	XPos   int             `json:"xPos"`
	YPos   int             `json:"yPos"`
	Width  int             `json:"width"`
	Height int             `json:"height"`
	Widget dashboardWidget `json:"widget"`
}

type dashboardWidget struct {
	Title         string `json:"title"`
	SectionHeader struct {
		Subtitle     string `json:"subtitle"`
		DividerBelow bool   `json:"dividerBelow"`
	} `json:"sectionHeader"`
	IncidentList *struct {
		MonitoredResources []map[string]any `json:"monitoredResources"`
		PolicyNames        []string         `json:"policyNames"`
	} `json:"incidentList"`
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

func TestDashboardHasClientTapPercentilePanel(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	assert.NotEmpty(t, dashboard.DisplayName)

	var tapWidgets []dashboardWidget
	for _, widget := range dashboardWidgets(dashboard) {
		if strings.HasPrefix(widget.Title, "Client Tap Latency") {
			tapWidgets = append(tapWidgets, widget)
		}
	}
	require.Len(t, tapWidgets, 1)

	widget := tapWidgets[0]
	require.Len(t, widget.XYChart.DataSets, 1, widget.Title)
	dataSet := widget.XYChart.DataSets[0]

	query := dataSet.TimeSeriesQuery.PrometheusQuery
	assert.Contains(t, query, "logging_googleapis_com:user_parlay_client_interaction_ms_bucket", widget.Title)
	assert.Contains(t, query, "histogram_quantile(0.95", widget.Title)
	assert.Contains(t, query, "sum by (le, kind, route, basis)", widget.Title)
	assert.Contains(t, query, "increase(", widget.Title)
	assert.Contains(t, query, "[1h]", widget.Title)
	assert.Contains(t, query, "topk(5,", widget.Title)
	assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.route}", widget.Title)
	assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.kind}", widget.Title)
	assert.Contains(t, dataSet.LegendTemplate, "${metric.labels.basis}", widget.Title)
	assert.Equal(t, "ms", widget.XYChart.YAxis.Label, widget.Title)
}

func TestDashboardIsMosaicWithFourSections(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	require.NotEmpty(t, dashboard.MosaicLayout.Tiles)
	assert.Equal(t, 12, dashboard.MosaicLayout.Columns)

	sections := make([]string, 0, 4)
	panelsBySection := make(map[string][]string)
	current := ""
	for _, tile := range dashboard.MosaicLayout.Tiles {
		assert.GreaterOrEqual(t, tile.Width, 1)
		assert.GreaterOrEqual(t, tile.Height, 1)
		assert.GreaterOrEqual(t, tile.XPos, 0)
		assert.GreaterOrEqual(t, tile.YPos, 0)
		assert.LessOrEqual(t, tile.XPos+tile.Width, dashboard.MosaicLayout.Columns)

		if tile.Widget.SectionHeader.Subtitle != "" {
			current = tile.Widget.Title
			sections = append(sections, current)
			continue
		}
		require.NotEmpty(t, current, "panel %q is outside a section", tile.Widget.Title)
		panelsBySection[current] = append(panelsBySection[current], tile.Widget.Title)
	}

	assert.Equal(t, []string{"Is it up?", "Is it fast?", "Is the data fresh?", "What does it cost?"}, sections)
	assert.ElementsMatch(t, []string{
		"Alert status",
		"Visitors: Daily Active Users & Full-Page Views",
		"HTTP 429s & 5xx",
		"Failed starts",
		"Backup errors",
	}, panelsBySection["Is it up?"])
	assert.ElementsMatch(t, []string{
		"Slow requests",
		"App Request Latency (p50 / p95)",
		"Slowest 5 Routes (p95, 1h)",
		"Client Tap Latency p95 by Route (ms)",
		"Startup Latency p95 (ms)",
		"Slow SQLite",
	}, panelsBySection["Is it fast?"])
	assert.ElementsMatch(t, []string{
		"Refresh & Prefill Failures",
		"Eval Snapshot Failures",
		"3rd-Party Request Latency p95 & Errors",
		"Paid API Credits Remaining",
	}, panelsBySection["Is the data fresh?"])
	assert.ElementsMatch(t, []string{
		"Daily Billable Instance Time",
		"Instance Count",
		"Memory & CPU Utilization (p95)",
		"GCS Bucket Size & Writes",
	}, panelsBySection["What does it cost?"])

	status := requireDashboardWidget(t, dashboard, "Alert status")
	require.NotNil(t, status.IncidentList)
	assert.Empty(t, status.IncidentList.PolicyNames)
}

func TestDashboardPercentileAndCountQueries(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	sawHistogram := false
	sawTopk := false
	for _, widget := range dashboardWidgets(dashboard) {
		for _, dataSet := range widget.XYChart.DataSets {
			query := dataSet.TimeSeriesQuery.PrometheusQuery
			if query == "" {
				continue
			}
			if strings.Contains(query, "_bucket") {
				sawHistogram = true
				assert.Contains(t, query, "histogram_quantile(", widget.Title)
				assert.Contains(t, query, "sum by (le", widget.Title)
				assert.Contains(t, query, "increase(", widget.Title)
				assert.NotContains(t, query, "sum_over_time(", widget.Title)
			} else {
				assert.NotContains(t, query, "increase(", widget.Title)
				assert.Contains(t, query, "sum_over_time(", widget.Title)
			}
			if strings.Contains(query, "topk(5,") {
				sawTopk = true
				assert.Contains(t, query, "[1h]", widget.Title)
			}
		}
	}
	assert.True(t, sawHistogram)
	assert.True(t, sawTopk)

	app := requireDashboardWidget(t, dashboard, "App Request Latency (p50 / p95)")
	require.Len(t, app.XYChart.DataSets, 2)
	p50 := app.XYChart.DataSets[0].TimeSeriesQuery.PrometheusQuery
	assert.Contains(t, p50, "histogram_quantile(0.50")
	assert.Contains(t, p50, "logging_googleapis_com:user_parlay_endpoint_latency_ms_bucket")
	assert.Contains(t, p50, "sum by (le)")
	p95 := app.XYChart.DataSets[1].TimeSeriesQuery.PrometheusQuery
	assert.Contains(t, p95, "histogram_quantile(0.95")
	assert.Contains(t, p95, "logging_googleapis_com:user_parlay_endpoint_latency_ms_bucket")
	assert.Contains(t, p95, "sum by (le)")

	slowest := requireDashboardWidget(t, dashboard, "Slowest 5 Routes (p95, 1h)")
	require.Len(t, slowest.XYChart.DataSets, 1)
	query := slowest.XYChart.DataSets[0].TimeSeriesQuery.PrometheusQuery
	assert.Contains(t, query, "topk(5,")
	assert.Contains(t, query, "sum by (le, route)")
	assert.Contains(t, query, "[1h]")
	assert.NotContains(t, query, "ALIGN_PERCENTILE")
}

func TestApplyScriptAppliesClientInteractionMetric(t *testing.T) {
	t.Parallel()

	script := string(readFile(t, applyPath))
	assert.Contains(t, script, `for metric_source in "$METRICS_DIR"/*.json; do`)
	assert.Contains(t, script, `apply_log_metric_file "$metric_name" "$metric_file"`)
}

func TestDashboardHasCreditBurnDownPanel(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	byTitle := dashboardByTitle(dashboard)

	assert.NotContains(t, byTitle, "Paid API Credits Remaining & 3rd-Party Errors")
	assert.NotContains(t, byTitle, "Parlay API Credits Remaining")
	assert.NotContains(t, byTitle, "The Odds API Credits Remaining")

	widget := requireDashboardWidget(t, dashboard, "Paid API Credits Remaining")
	require.Len(t, widget.XYChart.DataSets, 1, widget.Title)

	query := widget.XYChart.DataSets[0].TimeSeriesQuery.PrometheusQuery
	assert.Contains(t, query, "parlay_odds_credits_remaining_sum", widget.Title)
	assert.Contains(t, query, "parlay_odds_credits_remaining_count", widget.Title)
	assert.Contains(t, query, `provider=~"parlay|odds"`, widget.Title)
	assert.Contains(t, query, "last_over_time", widget.Title)
	assert.Contains(t, query, "sum_over_time", widget.Title)

	values := make([]float64, 0, len(widget.XYChart.Thresholds))
	for _, th := range widget.XYChart.Thresholds {
		assert.NotEmpty(t, th.Label)
		values = append(values, th.Value)
	}
	assert.ElementsMatch(t, []float64{150, 50, 40, 25}, values)
}

func TestApplyScriptDefinesCreditAlerts(t *testing.T) {
	t.Parallel()

	metric := readDefinition[logMetric](t, "metrics/credit-floor-hits.json")
	assert.Equal(t, "parlay_credit_floor_hits", metric.Name)
	assert.Contains(t, metric.Filter, "odds lines paused below credit floor")
	assert.Contains(t, metric.Filter, "odds props paused below credit floor")
	assert.Contains(t, metric.Filter, "odds enrich paused below credit floor")
	assert.Contains(t, metric.Filter, "fallback props paused below credit floor")

	creditsLow := readDefinition[alertPolicy](t, "policies/credits-low.json")
	assert.Equal(t, "Parlay Club — Paid API Credits Low", creditsLow.DisplayName)
	creditFloor := readDefinition[alertPolicy](t, "policies/credit-floor.json")
	assert.Equal(t, "Parlay Club — Credit Floor Hit", creditFloor.DisplayName)

	script := string(readFile(t, applyPath))
	assert.Contains(t, script, `for policy_source in "$POLICIES_DIR"/*.json; do`)
	assert.Contains(t, script, `apply_policy "$display_name" "$policy_file"`)
}

func TestEvalSnapshotFailureMetricAndAlerts(t *testing.T) {
	t.Parallel()

	metric := readDefinition[logMetric](t, evalFailureMetricPath)
	assert.Equal(t, evalFailureMetricName, metric.Name)
	assert.Equal(t, "DELTA", metric.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", metric.MetricDescriptor.ValueType)
	assert.Contains(t, metric.Filter, `resource.type="cloud_run_revision"`)
	assert.Contains(t, metric.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, metric.Filter, `jsonPayload.message="eval snapshot refresh failed"`)

	http429 := readDefinition[alertPolicy](t, http429PolicyPath)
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
	assert.InDelta(t, 2, cond429.ThresholdValue, 0.0001)
	assert.Equal(t, "0s", cond429.Duration)
	assert.Equal(t, 1, cond429.Trigger.Count)

	evalPolicy := readDefinition[alertPolicy](t, evalFailurePolicyPath)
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
	assert.InDelta(t, 4, condEval.ThresholdValue, 0.0001)
	assert.Equal(t, "0s", condEval.Duration)
	assert.Equal(t, 1, condEval.Trigger.Count)
}

// readClientMetric reads the definition file apply.sh deploys, so the test
// checks the definition itself instead of a copy.
func readClientMetric(t *testing.T) logMetric {
	t.Helper()

	return readDefinition[logMetric](t, clientMetricPath)
}

func readDefinition[T any](t *testing.T, path string) T {
	t.Helper()

	var out T
	require.NoError(t, json.Unmarshal(readFile(t, path), &out))
	return out
}

func readDashboard(t *testing.T) monitoringDashboard {
	t.Helper()

	var dashboard monitoringDashboard
	require.NoError(t, json.Unmarshal(readFile(t, dashboardPath), &dashboard))
	return dashboard
}

func dashboardWidgets(dashboard monitoringDashboard) []dashboardWidget {
	widgets := make([]dashboardWidget, 0, len(dashboard.MosaicLayout.Tiles))
	for _, tile := range dashboard.MosaicLayout.Tiles {
		widgets = append(widgets, tile.Widget)
	}
	if len(widgets) == 0 {
		widgets = append(widgets, dashboard.GridLayout.Widgets...)
	}
	return widgets
}

func dashboardByTitle(dashboard monitoringDashboard) map[string]dashboardWidget {
	byTitle := make(map[string]dashboardWidget)
	for _, widget := range dashboardWidgets(dashboard) {
		if widget.Title != "" {
			byTitle[widget.Title] = widget
		}
	}
	return byTitle
}

func requireDashboardWidget(t *testing.T, dashboard monitoringDashboard, title string) dashboardWidget {
	t.Helper()

	widget, ok := dashboardByTitle(dashboard)[title]
	require.True(t, ok, "missing widget %q", title)
	return widget
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()

	//nolint:gosec // the test reads a manifest committed beside it.
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	return data
}
