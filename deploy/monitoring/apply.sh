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
METRICS_DIR="${SCRIPT_DIR}/metrics"
POLICIES_DIR="${SCRIPT_DIR}/policies"

say() { printf '\n==> %s\n' "$*"; }
ok() { printf '    %s\n' "$*"; }

render_definition() {
	local source_file="$1"
	local output_file="$2"
	python3 - "$source_file" "$output_file" "$SERVICE" "$CHANNEL_NAME" <<'PY'
import json
import sys

source, output, service, channel = sys.argv[1:5]
with open(source, encoding="utf-8") as f:
    text = f.read()
text = text.replace("${SERVICE}", service).replace("${CHANNEL_NAME}", channel)
json.loads(text)
with open(output, encoding="utf-8") as f:
    f.write(text)
PY
}

json_field() {
	python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$1" "$2"
}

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

say "Applying log-based metrics from $METRICS_DIR"

for metric_source in "$METRICS_DIR"/*.json; do
	metric_file="${TMP_DIR}/metric-$(basename "$metric_source")"
	render_definition "$metric_source" "$metric_file"
	metric_name=$(json_field "$metric_file" name)
	apply_log_metric_file "$metric_name" "$metric_file"
done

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

say "Applying alert policies from $POLICIES_DIR"

for policy_source in "$POLICIES_DIR"/*.json; do
	policy_file="${TMP_DIR}/policy-$(basename "$policy_source")"
	render_definition "$policy_source" "$policy_file"
	display_name=$(json_field "$policy_file" displayName)
	apply_policy "$display_name" "$policy_file"
done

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
