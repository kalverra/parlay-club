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
	TimeSeriesTable struct {
		DataSets []struct {
			TimeSeriesQuery struct {
				PrometheusQuery string `json:"prometheusQuery"`
			} `json:"timeSeriesQuery"`
		} `json:"dataSets"`
		ColumnSettings []struct {
			Column      string `json:"column"`
			Visible     bool   `json:"visible"`
			DisplayName string `json:"displayName"`
		} `json:"columnSettings"`
	} `json:"timeSeriesTable"`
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

func TestDashboardIsMosaicWithFiveSections(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	require.NotEmpty(t, dashboard.MosaicLayout.Tiles)
	assert.Equal(t, 12, dashboard.MosaicLayout.Columns)

	sections := make([]string, 0, 5)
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

	assert.Equal(t, []string{
		"Is it up?",
		"Is it fast?",
		"Is the data fresh?",
		"What does it cost?",
		"Who uses what?",
	}, sections)
	assert.ElementsMatch(t, []string{
		"Alert status",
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
		"SQLite p95 by Route & Slow Queries",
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
	assert.ElementsMatch(t, []string{
		"Unique Users (last 24 hours, 7 days, 30 days)",
		"Active Minutes by Person (last 24 hours)",
		"Active Minutes by Screen (last 24 hours)",
		"Active Minutes by Screen and Person (last 24 hours)",
		"Page Views by Screen (last 24 hours)",
		"Top 15 Buttons by Taps (last 24 hours)",
		"Buttons by People (last 24 hours)",
	}, panelsBySection["Who uses what?"])

	status := requireDashboardWidget(t, dashboard, "Alert status")
	require.NotNil(t, status.IncidentList)
	assert.Empty(t, status.IncidentList.PolicyNames)
}

func TestEngagementMetricDefinitions(t *testing.T) {
	t.Parallel()

	activity := readDefinition[logMetric](t, "metrics/user-activity.json")
	assert.Equal(t, "parlay_user_activity", activity.Name)
	assert.Equal(t, "DELTA", activity.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", activity.MetricDescriptor.ValueType)
	assert.Contains(t, activity.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, activity.Filter, `jsonPayload.message="page view"`)
	assert.Contains(t, activity.Filter, `jsonPayload.message="screen time"`)
	assert.Contains(t, activity.Filter, `OR`)
	assert.Equal(t, map[string]string{
		"user_id": "EXTRACT(jsonPayload.user_id)",
		"person":  "EXTRACT(jsonPayload.person)",
	}, activity.LabelExtractors)
	activityLabels := make(map[string]string)
	for _, label := range activity.MetricDescriptor.Labels {
		assert.NotEmpty(t, label.Description, label.Key)
		activityLabels[label.Key] = label.ValueType
	}
	assert.Equal(t, map[string]string{"user_id": "INT64", "person": "STRING"}, activityLabels)

	views := readDefinition[logMetric](t, "metrics/page-views.json")
	assert.Equal(t, "parlay_page_views", views.Name)
	assert.Equal(t, "DELTA", views.MetricDescriptor.MetricKind)
	assert.Equal(t, "INT64", views.MetricDescriptor.ValueType)
	assert.Contains(t, views.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, views.Filter, `jsonPayload.message="page view"`)
	assert.Equal(t, map[string]string{
		"user_id": "EXTRACT(jsonPayload.user_id)",
		"person":  "EXTRACT(jsonPayload.person)",
		"screen":  "EXTRACT(jsonPayload.screen)",
	}, views.LabelExtractors)
	viewLabels := make(map[string]string)
	for _, label := range views.MetricDescriptor.Labels {
		assert.NotEmpty(t, label.Description, label.Key)
		viewLabels[label.Key] = label.ValueType
	}
	assert.Equal(t, map[string]string{
		"user_id": "INT64",
		"person":  "STRING",
		"screen":  "STRING",
	}, viewLabels)
}

func TestScreenTimeAndTapMetricDefinitions(t *testing.T) {
	t.Parallel()

	screen := readDefinition[logMetric](t, "metrics/screen-seconds.json")
	assert.Equal(t, "parlay_screen_seconds", screen.Name)
	assert.Equal(t, "DELTA", screen.MetricDescriptor.MetricKind)
	assert.Equal(t, "DISTRIBUTION", screen.MetricDescriptor.ValueType)
	assert.Equal(t, "s", screen.MetricDescriptor.Unit)
	assert.Contains(t, screen.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, screen.Filter, `jsonPayload.message="screen time"`)
	assert.Contains(t, screen.Filter, `jsonPayload.active_s:*`)
	assert.Equal(t, "EXTRACT(jsonPayload.active_s)", screen.ValueExtractor)
	assert.Equal(t, map[string]string{
		"user_id": "EXTRACT(jsonPayload.user_id)",
		"person":  "EXTRACT(jsonPayload.person)",
		"screen":  "EXTRACT(jsonPayload.screen)",
	}, screen.LabelExtractors)
	screenLabels := make(map[string]string)
	for _, label := range screen.MetricDescriptor.Labels {
		assert.NotEmpty(t, label.Description, label.Key)
		screenLabels[label.Key] = label.ValueType
	}
	assert.Equal(t, map[string]string{
		"user_id": "INT64",
		"person":  "STRING",
		"screen":  "STRING",
	}, screenLabels)

	taps := readDefinition[logMetric](t, "metrics/button-taps.json")
	assert.Equal(t, "parlay_button_taps", taps.Name)
	assert.Equal(t, "DELTA", taps.MetricDescriptor.MetricKind)
	assert.Equal(t, "DISTRIBUTION", taps.MetricDescriptor.ValueType)
	assert.Equal(t, "1", taps.MetricDescriptor.Unit)
	assert.Contains(t, taps.Filter, `resource.labels.service_name="${SERVICE}"`)
	assert.Contains(t, taps.Filter, `jsonPayload.message="button tap"`)
	assert.Contains(t, taps.Filter, `jsonPayload.count:*`)
	assert.Equal(t, "EXTRACT(jsonPayload.count)", taps.ValueExtractor)
	assert.Equal(t, map[string]string{
		"user_id": "EXTRACT(jsonPayload.user_id)",
		"person":  "EXTRACT(jsonPayload.person)",
		"screen":  "EXTRACT(jsonPayload.screen)",
		"action":  "EXTRACT(jsonPayload.action)",
	}, taps.LabelExtractors)
	tapLabels := make(map[string]string)
	for _, label := range taps.MetricDescriptor.Labels {
		assert.NotEmpty(t, label.Description, label.Key)
		tapLabels[label.Key] = label.ValueType
	}
	assert.Equal(t, map[string]string{
		"user_id": "INT64",
		"person":  "STRING",
		"screen":  "STRING",
		"action":  "STRING",
	}, tapLabels)

	for _, metric := range []logMetric{screen, taps} {
		assert.Equal(t, 64, metric.BucketOptions.ExponentialBuckets.NumFiniteBuckets, metric.Name)
		assert.InDelta(t, 1.2, metric.BucketOptions.ExponentialBuckets.GrowthFactor, 0.0001, metric.Name)
		assert.InDelta(t, 1.0, metric.BucketOptions.ExponentialBuckets.Scale, 0.0001, metric.Name)
	}
}

func TestDashboardWhoUsesWhatPanels(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	cases := []struct {
		title     string
		label     string
		value     string
		fragments []string
	}{
		{
			title: "Active Minutes by Person (last 24 hours)",
			label: "person",
			value: "Active minutes",
			fragments: []string{
				"sum by (user_id, person)",
				"sum_over_time(logging_googleapis_com:user_parlay_screen_seconds_sum{",
				"[1d]",
				"/ 60",
			},
		},
		{
			title: "Active Minutes by Screen (last 24 hours)",
			label: "screen",
			value: "Active minutes",
			fragments: []string{
				"sum by (screen)",
				"sum_over_time(logging_googleapis_com:user_parlay_screen_seconds_sum{",
				"[1d]",
				"/ 60",
			},
		},
		{
			title: "Active Minutes by Screen and Person (last 24 hours)",
			label: "screen",
			value: "Active minutes",
			fragments: []string{
				"sum by (screen, user_id, person)",
				"sum_over_time(logging_googleapis_com:user_parlay_screen_seconds_sum{",
				"[1d]",
				"/ 60",
			},
		},
		{
			title: "Page Views by Screen (last 24 hours)",
			label: "screen",
			value: "Page views",
			fragments: []string{
				"sum by (screen)",
				"sum_over_time(logging_googleapis_com:user_parlay_page_views{",
				"[1d]",
			},
		},
		{
			title: "Top 15 Buttons by Taps (last 24 hours)",
			label: "action",
			value: "Taps",
			fragments: []string{
				"topk(15,",
				"sum by (action)",
				"sum_over_time(logging_googleapis_com:user_parlay_button_taps_sum{",
				"[1d]",
			},
		},
		{
			title: "Buttons by People (last 24 hours)",
			label: "action",
			value: "People",
			fragments: []string{
				"count by (action)",
				"sum by (action, user_id)",
				"sum_over_time(logging_googleapis_com:user_parlay_button_taps_sum{",
				") > 0)",
				"and on(action)",
				"topk(15,",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			t.Parallel()

			widget := requireDashboardWidget(t, dashboard, tc.title)
			assert.Empty(t, widget.XYChart.DataSets, "expected a table widget")
			require.Len(t, widget.TimeSeriesTable.DataSets, 1)
			query := widget.TimeSeriesTable.DataSets[0].TimeSeriesQuery.PrometheusQuery
			assert.Contains(t, query, "sum_over_time(")
			assert.NotContains(t, query, "increase(")
			for _, fragment := range tc.fragments {
				assert.Contains(t, query, fragment)
			}

			settings := make(map[string]string)
			for _, setting := range widget.TimeSeriesTable.ColumnSettings {
				assert.True(t, setting.Visible, setting.Column)
				assert.NotEmpty(t, setting.DisplayName, setting.Column)
				settings[setting.Column] = setting.DisplayName
			}
			assert.Equal(t, tc.value, settings["value"])
			assert.NotEmpty(t, settings[tc.label])
			if strings.Contains(query, "person") {
				assert.NotEmpty(t, settings["person"])
				assert.NotEmpty(t, settings["user_id"], "the account keeps same-named people apart")
			}
		})
	}
}

func TestDashboardHasUniqueUsersPanel(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	widget := requireDashboardWidget(t, dashboard, "Unique Users (last 24 hours, 7 days, 30 days)")
	assert.Contains(t, widget.Title, "last 24 hours")
	require.Len(t, widget.XYChart.DataSets, 3)

	windows := []string{"[1d]", "[7d]", "[30d]"}
	legends := []string{"Last 24 hours", "Last 7 days", "Last 30 days"}
	for i, dataSet := range widget.XYChart.DataSets {
		query := dataSet.TimeSeriesQuery.PrometheusQuery
		assert.Contains(t, query, "count(sum by (user_id) (sum_over_time(")
		assert.Contains(
			t,
			query,
			"logging_googleapis_com:user_parlay_user_activity{monitored_resource=\"cloud_run_revision\"}"+windows[i],
		)
		assert.Contains(t, query, ") > 0)")
		assert.NotContains(t, query, "increase(")
		assert.Equal(t, legends[i], dataSet.LegendTemplate)
	}
	assert.Equal(t, "users", widget.XYChart.YAxis.Label)
}

func TestOldVisitorMetricsAreRetired(t *testing.T) {
	t.Parallel()

	var retired map[string][]string
	require.NoError(t, json.Unmarshal(readFile(t, "retired.json"), &retired))
	assert.ElementsMatch(t, []string{
		"parlay_daily_active_users",
		"parlay_full_page_visits",
	}, retired["metrics"])

	for _, path := range []string{"metrics/dau.json", "metrics/full-page-visits.json"} {
		_, err := os.Stat(path)
		assert.True(t, os.IsNotExist(err), "%s should be removed", path)
	}
	dashboard := string(readFile(t, dashboardPath))
	assert.NotContains(t, dashboard, "parlay_daily_active_users")
	assert.NotContains(t, dashboard, "parlay_full_page_visits")
}

func TestDashboardPercentileAndCountQueries(t *testing.T) {
	t.Parallel()

	dashboard := readDashboard(t)
	sawHistogram := false
	sawTopk := false
	for _, widget := range dashboardWidgets(dashboard) {
		for _, query := range dashboardQueries(widget) {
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
	return widgets
}

func dashboardQueries(widget dashboardWidget) []string {
	queries := make([]string, 0, len(widget.XYChart.DataSets)+len(widget.TimeSeriesTable.DataSets))
	for _, dataSet := range widget.XYChart.DataSets {
		if query := dataSet.TimeSeriesQuery.PrometheusQuery; query != "" {
			queries = append(queries, query)
		}
	}
	for _, dataSet := range widget.TimeSeriesTable.DataSets {
		if query := dataSet.TimeSeriesQuery.PrometheusQuery; query != "" {
			queries = append(queries, query)
		}
	}
	return queries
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
