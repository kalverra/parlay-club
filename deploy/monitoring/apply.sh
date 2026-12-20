#!/usr/bin/env bash
# Idempotently create or update the Cloud Monitoring dashboard, email
# notification channel, free-tier alerts, and billing budget notification link.
#
# Usage: deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]

set -euo pipefail

usage() {
	cat >&2 <<'EOF'
usage: deploy/monitoring/apply.sh PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]

Creates or updates:
  - Email notification channel for ALERT_EMAIL
  - 14-panel Cloud Run, App & GCS dashboard (deploy/monitoring/dashboard.json)
  - Log-based metrics for endpoints, 3rd-party APIs, browser taps, visitors, slow SQLite, credit floors, refresh failures, and eval snapshot failures
  - Seven alert policies: memory > 70%, 5xx >= 3 in 5m, HTTP 429 >= 1 in 5m, refresh failure >= 1 in 15m, eval snapshot failure >= 2 in 15m, paid API credits low, credit floor hit
  - Billing budget notification channel attachment (auto-detects BILLING_ACCOUNT if omitted)

Environment overrides:
  SERVICE      Cloud Run service name (default parlay-club)
  BUDGET_NAME  Billing budget display name (default "parlay-club monthly")
EOF
}

if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
	usage
	exit 2
fi

PROJECT_ID="${1#projects/}"
ALERT_EMAIL="$2"
BILLING_ACCOUNT="${3:-${BILLING_ACCOUNT:-}}"
BILLING_ACCOUNT="${BILLING_ACCOUNT#billingAccounts/}"

if [ -z "$PROJECT_ID" ] || [ -z "$ALERT_EMAIL" ]; then
	usage
	exit 2
fi

SERVICE="${SERVICE:-parlay-club}"
BUDGET_NAME="${BUDGET_NAME:-parlay-club monthly}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DASHBOARD_FILE="${SCRIPT_DIR}/dashboard.json"

say() { printf '\n==> %s\n' "$*"; }
ok() { printf '    %s\n' "$*"; }

for cmd in gcloud python3; do
	command -v "$cmd" >/dev/null 2>&1 || {
		echo "apply: $cmd not found" >&2
		exit 1
	}
done

if [ ! -f "$DASHBOARD_FILE" ]; then
	echo "apply: missing $DASHBOARD_FILE" >&2
	exit 1
fi

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

say "Ensuring Monitoring and Logging APIs are enabled in $PROJECT_ID"
gcloud services enable \
	monitoring.googleapis.com \
	logging.googleapis.com \
	--project="$PROJECT_ID" \
	--quiet

say "Ensuring email notification channel for $ALERT_EMAIL"
CHANNEL_NAME=$(gcloud beta monitoring channels list \
	--project="$PROJECT_ID" \
	--filter="type=\"email\" AND labels.email_address=\"${ALERT_EMAIL}\"" \
	--format='value(name)' \
	--limit=1)

if [ -n "$CHANNEL_NAME" ]; then
	ok "already exists: $CHANNEL_NAME"
else
	CHANNEL_NAME=$(gcloud beta monitoring channels create \
		--project="$PROJECT_ID" \
		--display-name="Parlay Club Alerts" \
		--type=email \
		--channel-labels="email_address=${ALERT_EMAIL}" \
		--format='value(name)')
	ok "created: $CHANNEL_NAME"
fi

say "Applying Cloud Monitoring dashboard from $DASHBOARD_FILE"
DASHBOARD_DISPLAY_NAME=$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["displayName"])' "$DASHBOARD_FILE")
EXISTING_DASHBOARD=$(gcloud monitoring dashboards list \
	--project="$PROJECT_ID" \
	--filter="displayName=\"${DASHBOARD_DISPLAY_NAME}\"" \
	--format='value(name)' \
	--limit=1)

if [ -n "$EXISTING_DASHBOARD" ]; then
	ETAG=$(gcloud monitoring dashboards describe "$EXISTING_DASHBOARD" \
		--project="$PROJECT_ID" \
		--format='value(etag)')
	python3 -c '
import json, sys
data = json.load(open(sys.argv[1]))
data["etag"] = sys.argv[2]
json.dump(data, open(sys.argv[3], "w"), indent=2)
' "$DASHBOARD_FILE" "$ETAG" "${TMP_DIR}/dashboard.json"
	gcloud monitoring dashboards update "$EXISTING_DASHBOARD" \
		--project="$PROJECT_ID" \
		--config-from-file="${TMP_DIR}/dashboard.json" \
		--quiet >/dev/null
	ok "updated: $EXISTING_DASHBOARD"
else
	CREATED_DASHBOARD=$(gcloud monitoring dashboards create \
		--project="$PROJECT_ID" \
		--config-from-file="$DASHBOARD_FILE" \
		--format='value(name)')
	ok "created: $CREATED_DASHBOARD"
fi

METRIC_NAME="parlay_refresh_failures"
METRIC_DESC="Count of refresh and game-day prefill partial failures"
METRIC_FILTER="resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND (jsonPayload.message=\"refresh failed\" OR jsonPayload.message=\"game-day prefill partial failure\")"

say "Ensuring log-based metric $METRIC_NAME"
if gcloud logging metrics describe "$METRIC_NAME" --project="$PROJECT_ID" >/dev/null 2>&1; then
	gcloud logging metrics update "$METRIC_NAME" \
		--project="$PROJECT_ID" \
		--description="$METRIC_DESC" \
		--log-filter="$METRIC_FILTER" \
		--quiet
	ok "updated: $METRIC_NAME"
else
	gcloud logging metrics create "$METRIC_NAME" \
		--project="$PROJECT_ID" \
		--description="$METRIC_DESC" \
		--log-filter="$METRIC_FILTER" \
		--quiet
	ok "created: $METRIC_NAME"
fi

apply_log_metric_file() {
	local name="$1"
	local config_file="$2"
	if gcloud logging metrics describe "$name" --project="$PROJECT_ID" >/dev/null 2>&1; then
		gcloud logging metrics update "$name" \
			--project="$PROJECT_ID" \
			--config-from-file="$config_file" \
			--quiet
		ok "updated: $name"
	else
		gcloud logging metrics create "$name" \
			--project="$PROJECT_ID" \
			--config-from-file="$config_file" \
			--quiet
		ok "created: $name"
	fi
}

say "Ensuring endpoint, third-party, client interaction, visitor, and SQLite log-based metrics"

cat >"${TMP_DIR}/metric-endpoint-latency.json" <<JSON
{
  "name": "parlay_endpoint_latency_ms",
  "description": "HTTP endpoint duration in ms by normalized route",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"http request\" AND jsonPayload.route:*",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "DISTRIBUTION",
    "unit": "ms",
    "labels": [
      {
        "key": "route",
        "valueType": "STRING",
        "description": "Normalized HTTP route pattern"
      }
    ]
  },
  "valueExtractor": "EXTRACT(jsonPayload.duration_ms)",
  "labelExtractors": {
    "route": "EXTRACT(jsonPayload.route)"
  },
  "bucketOptions": {
    "exponentialBuckets": {
      "numFiniteBuckets": 64,
      "growthFactor": 1.2,
      "scale": 1.0
    }
  }
}
JSON
apply_log_metric_file "parlay_endpoint_latency_ms" "${TMP_DIR}/metric-endpoint-latency.json"

cat >"${TMP_DIR}/metric-endpoint-db.json" <<JSON
{
  "name": "parlay_endpoint_db_ms",
  "description": "HTTP endpoint SQLite time in ms by normalized route",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"http request\" AND jsonPayload.db_ms>0",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "DISTRIBUTION",
    "unit": "ms",
    "labels": [
      {
        "key": "route",
        "valueType": "STRING",
        "description": "Normalized HTTP route pattern"
      }
    ]
  },
  "valueExtractor": "EXTRACT(jsonPayload.db_ms)",
  "labelExtractors": {
    "route": "EXTRACT(jsonPayload.route)"
  },
  "bucketOptions": {
    "exponentialBuckets": {
      "numFiniteBuckets": 64,
      "growthFactor": 1.2,
      "scale": 1.0
    }
  }
}
JSON
apply_log_metric_file "parlay_endpoint_db_ms" "${TMP_DIR}/metric-endpoint-db.json"

cat >"${TMP_DIR}/metric-client-interaction.json" <<JSON
{
  "name": "parlay_client_interaction_ms",
  "description": "Browser tap-to-paint duration in ms by interaction kind, canonical route, and basis",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"client timing\" AND jsonPayload.duration_ms:*",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "DISTRIBUTION",
    "unit": "ms",
    "labels": [
      {
        "key": "kind",
        "valueType": "STRING",
        "description": "Interaction kind (htmx or navigation)"
      },
      {
        "key": "route",
        "valueType": "STRING",
        "description": "Canonical destination route pattern"
      },
      {
        "key": "basis",
        "valueType": "STRING",
        "description": "Milestone the tap duration ends at (swap-paint, fcp, or dcl)"
      }
    ]
  },
  "valueExtractor": "EXTRACT(jsonPayload.duration_ms)",
  "labelExtractors": {
    "kind": "EXTRACT(jsonPayload.kind)",
    "route": "EXTRACT(jsonPayload.route)",
    "basis": "EXTRACT(jsonPayload.basis)"
  },
  "bucketOptions": {
    "exponentialBuckets": {
      "numFiniteBuckets": 64,
      "growthFactor": 1.2,
      "scale": 1.0
    }
  }
}
JSON
apply_log_metric_file "parlay_client_interaction_ms" "${TMP_DIR}/metric-client-interaction.json"

cat >"${TMP_DIR}/metric-third-party-latency.json" <<JSON
{
  "name": "parlay_third_party_latency_ms",
  "description": "Outbound 3rd-party API request latency in ms by provider",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"third party request\"",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "DISTRIBUTION",
    "unit": "ms",
    "labels": [
      {
        "key": "provider",
        "valueType": "STRING",
        "description": "Upstream provider (odds, parlay, espn, weather, nflverse)"
      }
    ]
  },
  "valueExtractor": "EXTRACT(jsonPayload.duration_ms)",
  "labelExtractors": {
    "provider": "EXTRACT(jsonPayload.provider)"
  },
  "bucketOptions": {
    "exponentialBuckets": {
      "numFiniteBuckets": 64,
      "growthFactor": 1.2,
      "scale": 1.0
    }
  }
}
JSON
apply_log_metric_file "parlay_third_party_latency_ms" "${TMP_DIR}/metric-third-party-latency.json"

cat >"${TMP_DIR}/metric-third-party-errors.json" <<JSON
{
  "name": "parlay_third_party_errors",
  "description": "Count of 3rd-party HTTP errors (>=400 or transport error) by provider",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"third party request\" AND (jsonPayload.status>=400 OR jsonPayload.error:*)",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64",
    "labels": [
      {
        "key": "provider",
        "valueType": "STRING",
        "description": "Upstream provider"
      }
    ]
  },
  "labelExtractors": {
    "provider": "EXTRACT(jsonPayload.provider)"
  }
}
JSON
apply_log_metric_file "parlay_third_party_errors" "${TMP_DIR}/metric-third-party-errors.json"

cat >"${TMP_DIR}/metric-odds-credits.json" <<JSON
{
  "name": "parlay_odds_credits_remaining",
  "description": "Remaining paid API credits reported by upstream headers",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"third party request\" AND jsonPayload.credits_remaining:*",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "DISTRIBUTION",
    "labels": [
      {
        "key": "provider",
        "valueType": "STRING",
        "description": "Paid odds provider (odds or parlay)"
      }
    ]
  },
  "valueExtractor": "EXTRACT(jsonPayload.credits_remaining)",
  "labelExtractors": {
    "provider": "EXTRACT(jsonPayload.provider)"
  },
  "bucketOptions": {
    "linearBuckets": {
      "numFiniteBuckets": 50,
      "width": 25.0,
      "offset": 0.0
    }
  }
}
JSON
apply_log_metric_file "parlay_odds_credits_remaining" "${TMP_DIR}/metric-odds-credits.json"

cat >"${TMP_DIR}/metric-dau.json" <<JSON
{
  "name": "parlay_daily_active_users",
  "description": "Unique signed-in users per Eastern calendar day",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"daily active user\"",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64"
  }
}
JSON
apply_log_metric_file "parlay_daily_active_users" "${TMP_DIR}/metric-dau.json"

cat >"${TMP_DIR}/metric-full-page-visits.json" <<JSON
{
  "name": "parlay_full_page_visits",
  "description": "Full-page GET requests by route",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"http request\" AND jsonPayload.full_page=true",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64",
    "labels": [
      {
        "key": "route",
        "valueType": "STRING",
        "description": "Normalized HTTP route pattern"
      }
    ]
  },
  "labelExtractors": {
    "route": "EXTRACT(jsonPayload.route)"
  }
}
JSON
apply_log_metric_file "parlay_full_page_visits" "${TMP_DIR}/metric-full-page-visits.json"

cat >"${TMP_DIR}/metric-slow-sqlite.json" <<JSON
{
  "name": "parlay_slow_sqlite",
  "description": "Count of slow SQLite queries",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=~\"^slow sqlite\"",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64"
  }
}
JSON
apply_log_metric_file "parlay_slow_sqlite" "${TMP_DIR}/metric-slow-sqlite.json"

cat >"${TMP_DIR}/metric-credit-floor-hits.json" <<JSON
{
  "name": "parlay_credit_floor_hits",
  "description": "Count of paid API calls paused because remaining credits fell below a floor",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND (jsonPayload.message=\"odds lines paused below credit floor\" OR jsonPayload.message=\"odds props paused below credit floor\" OR jsonPayload.message=\"odds enrich paused below credit floor\" OR jsonPayload.message=\"fallback props paused below credit floor\")",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64"
  }
}
JSON
apply_log_metric_file "parlay_credit_floor_hits" "${TMP_DIR}/metric-credit-floor-hits.json"

cat >"${TMP_DIR}/metric-eval-snapshot-failures.json" <<JSON
{
  "name": "parlay_eval_snapshot_failures",
  "description": "Count of eval snapshot refresh failures",
  "filter": "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${SERVICE}\" AND jsonPayload.message=\"eval snapshot refresh failed\"",
  "metricDescriptor": {
    "metricKind": "DELTA",
    "valueType": "INT64"
  }
}
JSON
apply_log_metric_file "parlay_eval_snapshot_failures" "${TMP_DIR}/metric-eval-snapshot-failures.json"

apply_policy() {
	local display_name="$1"
	local policy_file="$2"
	local existing

	existing=$(gcloud monitoring policies list \
		--project="$PROJECT_ID" \
		--filter="displayName=\"${display_name}\"" \
		--format='value(name)' \
		--limit=1)

	if [ -n "$existing" ]; then
		gcloud monitoring policies update "$existing" \
			--project="$PROJECT_ID" \
			--policy-from-file="$policy_file" \
			--quiet >/dev/null
		ok "updated ${display_name}: $existing"
	else
		local created
		created=$(gcloud monitoring policies create \
			--project="$PROJECT_ID" \
			--policy-from-file="$policy_file" \
			--format='value(name)')
		ok "created ${display_name}: $created"
	fi
}

say "Applying alert policies"

cat >"${TMP_DIR}/policy-memory.json" <<JSON
{
  "displayName": "Parlay Club — Memory > 70%",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "Container memory utilization p95 > 70% for 5m",
      "conditionThreshold": {
        "filter": "metric.type=\"run.googleapis.com/container/memory/utilizations\" AND resource.type=\"cloud_run_revision\" AND resource.label.service_name=\"${SERVICE}\"",
        "aggregations": [
          {
            "alignmentPeriod": "60s",
            "perSeriesAligner": "ALIGN_PERCENTILE_95",
            "crossSeriesReducer": "REDUCE_MAX"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 0.7,
        "duration": "300s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — Memory > 70%" "${TMP_DIR}/policy-memory.json"

cat >"${TMP_DIR}/policy-5xx.json" <<JSON
{
  "displayName": "Parlay Club — 5xx >= 3 in 5m",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "HTTP 5xx count >= 3 in 5m",
      "conditionThreshold": {
        "filter": "metric.type=\"run.googleapis.com/request_count\" AND resource.type=\"cloud_run_revision\" AND resource.label.service_name=\"${SERVICE}\" AND metric.label.response_code_class=\"5xx\"",
        "aggregations": [
          {
            "alignmentPeriod": "300s",
            "perSeriesAligner": "ALIGN_SUM",
            "crossSeriesReducer": "REDUCE_SUM"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 2,
        "duration": "0s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — 5xx >= 3 in 5m" "${TMP_DIR}/policy-5xx.json"

cat >"${TMP_DIR}/policy-refresh.json" <<JSON
{
  "displayName": "Parlay Club — Refresh failures",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "Refresh or game-day prefill partial failure >= 1 in 15m",
      "conditionThreshold": {
        "filter": "metric.type=\"logging.googleapis.com/user/${METRIC_NAME}\" AND resource.type=\"cloud_run_revision\"",
        "aggregations": [
          {
            "alignmentPeriod": "900s",
            "perSeriesAligner": "ALIGN_SUM",
            "crossSeriesReducer": "REDUCE_SUM"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 0,
        "duration": "0s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — Refresh failures" "${TMP_DIR}/policy-refresh.json"

cat >"${TMP_DIR}/policy-credits-low.json" <<JSON
{
  "displayName": "Parlay Club — Paid API Credits Low",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "Parlay API < 200 (floor 150) or The Odds API < 60 (floor 40)",
      "conditionPrometheusQueryLanguage": {
        "query": "(sum by (provider) (sum_over_time(logging_googleapis_com:user_parlay_odds_credits_remaining_sum{monitored_resource=\"cloud_run_revision\",provider=\"parlay\"}[24h])) / (sum by (provider) (sum_over_time(logging_googleapis_com:user_parlay_odds_credits_remaining_count{monitored_resource=\"cloud_run_revision\",provider=\"parlay\"}[24h])) > 0) < 200) or (sum by (provider) (sum_over_time(logging_googleapis_com:user_parlay_odds_credits_remaining_sum{monitored_resource=\"cloud_run_revision\",provider=\"odds\"}[24h])) / (sum by (provider) (sum_over_time(logging_googleapis_com:user_parlay_odds_credits_remaining_count{monitored_resource=\"cloud_run_revision\",provider=\"odds\"}[24h])) > 0) < 60)",
        "duration": "300s",
        "evaluationInterval": "300s"
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — Paid API Credits Low" "${TMP_DIR}/policy-credits-low.json"

cat >"${TMP_DIR}/policy-credit-floor.json" <<JSON
{
  "displayName": "Parlay Club — Credit Floor Hit",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "Paid API call paused below credit floor >= 1 in 15m",
      "conditionThreshold": {
        "filter": "metric.type=\"logging.googleapis.com/user/parlay_credit_floor_hits\" AND resource.type=\"cloud_run_revision\"",
        "aggregations": [
          {
            "alignmentPeriod": "900s",
            "perSeriesAligner": "ALIGN_SUM",
            "crossSeriesReducer": "REDUCE_SUM"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 0,
        "duration": "0s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — Credit Floor Hit" "${TMP_DIR}/policy-credit-floor.json"

cat >"${TMP_DIR}/policy-http-429.json" <<JSON
{
  "displayName": "Parlay Club — HTTP 429s",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "HTTP 429 count >= 1 in 5m",
      "conditionThreshold": {
        "filter": "metric.type=\"run.googleapis.com/request_count\" AND resource.type=\"cloud_run_revision\" AND resource.label.service_name=\"${SERVICE}\" AND metric.label.response_code=\"429\"",
        "aggregations": [
          {
            "alignmentPeriod": "300s",
            "perSeriesAligner": "ALIGN_SUM",
            "crossSeriesReducer": "REDUCE_SUM"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 0,
        "duration": "0s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — HTTP 429s" "${TMP_DIR}/policy-http-429.json"

cat >"${TMP_DIR}/policy-eval-snapshot-failures.json" <<JSON
{
  "displayName": "Parlay Club — Eval Snapshot Failures",
  "combiner": "OR",
  "enabled": true,
  "notificationChannels": ["${CHANNEL_NAME}"],
  "conditions": [
    {
      "displayName": "Eval snapshot refresh failure >= 2 in 15m",
      "conditionThreshold": {
        "filter": "metric.type=\"logging.googleapis.com/user/parlay_eval_snapshot_failures\" AND resource.type=\"cloud_run_revision\"",
        "aggregations": [
          {
            "alignmentPeriod": "900s",
            "perSeriesAligner": "ALIGN_SUM",
            "crossSeriesReducer": "REDUCE_SUM"
          }
        ],
        "comparison": "COMPARISON_GT",
        "thresholdValue": 1,
        "duration": "0s",
        "trigger": {
          "count": 1
        }
      }
    }
  ]
}
JSON
apply_policy "Parlay Club — Eval Snapshot Failures" "${TMP_DIR}/policy-eval-snapshot-failures.json"

say "Attaching email channel to billing budget \"$BUDGET_NAME\""
if [ -z "$BILLING_ACCOUNT" ]; then
	BILLING_ACCOUNT=$(gcloud billing projects describe "$PROJECT_ID" \
		--format='value(billingAccountName)' 2>/dev/null || true)
	BILLING_ACCOUNT="${BILLING_ACCOUNT#billingAccounts/}"
fi

if [ -z "$BILLING_ACCOUNT" ]; then
	ok "warning: could not determine billing account; pass BILLING_ACCOUNT as 3rd arg to link budget"
else
	BUDGET_ID=$(gcloud billing budgets list \
		--billing-account="$BILLING_ACCOUNT" \
		--filter="displayName=\"${BUDGET_NAME}\"" \
		--format='value(name)' \
		--limit=1 2>/dev/null || true)
	if [ -n "$BUDGET_ID" ]; then
		gcloud billing budgets update "$BUDGET_ID" \
			--billing-account="$BILLING_ACCOUNT" \
			--notifications-rule-monitoring-notification-channels="$CHANNEL_NAME" \
			--quiet >/dev/null
		ok "updated budget: $BUDGET_ID"
	else
		ok "warning: budget \"$BUDGET_NAME\" not found on billingAccounts/${BILLING_ACCOUNT}; run deploy/setup.sh first"
	fi
fi

say "Monitoring setup complete"
