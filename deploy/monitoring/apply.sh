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
  - 6-panel Cloud Run & GCS dashboard (deploy/monitoring/dashboard.json)
  - Log-based metric for refresh / game-day prefill failures
  - Three alert policies: memory > 70%, 5xx >= 3 in 5m, refresh failure >= 1 in 15m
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
		gcloud monitoring policies delete "$existing" \
			--project="$PROJECT_ID" \
			--quiet
	fi

	local created
	created=$(gcloud monitoring policies create \
		--project="$PROJECT_ID" \
		--policy-from-file="$policy_file" \
		--format='value(name)')
	ok "${display_name}: $created"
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
