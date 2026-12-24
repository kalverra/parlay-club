#!/usr/bin/env bash
# Idempotently create or update the Cloud Monitoring dashboard, email
# notification channel, free-tier alerts, and billing budget notification link.
#
# Usage: deploy/monitoring/apply.sh [--check] PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]

set -euo pipefail

usage() {
	cat >&2 <<'EOF'
usage: deploy/monitoring/apply.sh [--check] PROJECT_ID ALERT_EMAIL [BILLING_ACCOUNT]

Creates or updates:
  - Email notification channel for ALERT_EMAIL
  - Four-section Cloud Run, App & GCS dashboard (deploy/monitoring/dashboard.json)
  - Log-based metrics from deploy/monitoring/metrics/*.json
  - Alert policies from deploy/monitoring/policies/*.json
  - Billing budget notification channel attachment (auto-detects BILLING_ACCOUNT if omitted)
  - Deletes live metrics, policies, and dashboards named in deploy/monitoring/retired.json

With --check, compares the repo definitions and retired list with the live project,
writes nothing, and exits 1 on drift.

Environment overrides:
  SERVICE      Cloud Run service name (default parlay-club)
  BUDGET_NAME  Billing budget display name (default "parlay-club monthly")
EOF
}

CHECK=0
if [ "${1:-}" = "--check" ]; then
	CHECK=1
	shift
fi

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
	usage
	exit 0
fi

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
RETIRED_FILE="${SCRIPT_DIR}/retired.json"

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
with open(output, "w", encoding="utf-8") as f:
    f.write(text)
PY
}

json_field() {
	python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$1" "$2"
}

retired_names() {
	python3 -c '
import json
import sys

with open(sys.argv[1], encoding="utf-8") as f:
    data = json.load(f)
for name in data.get(sys.argv[2], []):
    print(name)
' "$RETIRED_FILE" "$1"
}

find_resource_by_display_name() {
	python3 -c '
import json
import sys

with open(sys.argv[1], encoding="utf-8") as f:
    items = json.load(f)
for item in items:
    if item.get("displayName") == sys.argv[2]:
        print(item.get("name", ""))
        break
' "$1" "$2"
}

check_drift() {
	python3 - \
		"${TMP_DIR}/expected-metrics" \
		"${TMP_DIR}/expected-policies" \
		"$DASHBOARD_FILE" \
		"$RETIRED_FILE" \
		"${TMP_DIR}/live-metrics.json" \
		"${TMP_DIR}/live-policies.json" \
		"${TMP_DIR}/live-dashboards.json" \
		"$CHANNEL_NAME" <<'PY'
import glob
import json
import os
import sys

(
    metrics_dir,
    policies_dir,
    dashboard_file,
    retired_file,
    live_metrics_file,
    live_policies_file,
    live_dashboards_file,
    channel_name,
) = sys.argv[1:9]


def load_json(path, default):
    if not os.path.exists(path):
        return default
    with open(path, encoding="utf-8") as f:
        text = f.read().strip()
    if not text:
        return default
    return json.loads(text)


def fmt(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def is_default(value, key=""):
    if isinstance(value, bool):
        return value is False
    if isinstance(value, (int, float)):
        return value == 0
    if isinstance(value, str):
        return value == "" or (key == "valueType" and value == "STRING")
    if isinstance(value, list):
        return len(value) == 0
    if isinstance(value, dict):
        return all(is_default(child, name) for name, child in value.items())
    return False


def diffs(expected, live, path=""):
    out = []
    if isinstance(expected, dict):
        if not isinstance(live, dict):
            return [(path or "<root>", expected, live)]
        for key in expected:
            child = f"{path}.{key}" if path else key
            if key not in live:
                if not is_default(expected[key], key):
                    out.append((child, expected[key], "<missing>"))
            else:
                out.extend(diffs(expected[key], live[key], child))
    elif isinstance(expected, list):
        if not isinstance(live, list):
            return [(path or "<root>", expected, live)]
        if len(expected) != len(live):
            return [(path or "<root>", expected, live)]
        for i, (want, got) in enumerate(zip(expected, live)):
            out.extend(diffs(want, got, f"{path}[{i}]"))
    else:
        if isinstance(expected, bool) != isinstance(live, bool) or expected != live:
            out.append((path or "<root>", expected, live))
    return out


def metric_name(item):
    name = item.get("name", "")
    if isinstance(name, str) and "/" in name:
        return name.rsplit("/", 1)[-1]
    return name


expected_metrics = {}
for path in sorted(glob.glob(os.path.join(metrics_dir, "*.json"))):
    data = load_json(path, {})
    expected_metrics[data.get("name", "")] = (os.path.basename(path), data)

expected_policies = {}
for path in sorted(glob.glob(os.path.join(policies_dir, "*.json"))):
    data = load_json(path, {})
    expected_policies[data.get("displayName", "")] = (os.path.basename(path), data)

dashboard = load_json(dashboard_file, {})
expected_dashboards = {dashboard.get("displayName", ""): ("dashboard.json", dashboard)}

live_metrics = {}
for item in load_json(live_metrics_file, []):
    name = metric_name(item)
    if not name:
        continue
    normalized = dict(item)
    normalized["name"] = name
    live_metrics[name] = normalized

live_policies = {}
for item in load_json(live_policies_file, []):
    name = item.get("displayName", "")
    if name:
        live_policies[name] = item

live_dashboards = {}
for item in load_json(live_dashboards_file, []):
    name = item.get("displayName", "")
    if name:
        live_dashboards[name] = item

retired = load_json(retired_file, {})
retired_metrics = set(retired.get("metrics", []))
retired_policies = set(retired.get("policies", []))
retired_dashboards = set(retired.get("dashboards", []))

problems = []


def compare(kind, expected, live):
    for name in sorted(expected):
        if not name:
            continue
        source, wanted = expected[name]
        if name not in live:
            problems.append(f"missing {kind} {name} ({source})")
            continue
        found = diffs(wanted, live[name])
        if found:
            problems.append(f"changed {kind} {name} ({source}):")
            for path, want, got in found:
                problems.append(f"  {path}: repo={fmt(want)} live={fmt(got)}")


compare("metric", expected_metrics, live_metrics)
compare("policy", expected_policies, live_policies)
compare("dashboard", expected_dashboards, live_dashboards)

for name in sorted(live_metrics):
    if name.startswith("parlay_") and name not in expected_metrics and name not in retired_metrics:
        problems.append(f"unknown metric {name}")

for name in sorted(live_policies):
    if name.startswith("Parlay Club") and name not in expected_policies and name not in retired_policies:
        problems.append(f"unknown policy {name}")

for name in sorted(live_dashboards):
    if name.startswith("Parlay Club") and name not in expected_dashboards and name not in retired_dashboards:
        problems.append(f"unknown dashboard {name}")

for name in sorted(retired_metrics):
    if name in live_metrics:
        problems.append(f"retired metric {name} is still live")

for name in sorted(retired_policies):
    if name in live_policies:
        problems.append(f"retired policy {name} is still live")

for name in sorted(retired_dashboards):
    if name in live_dashboards:
        problems.append(f"retired dashboard {name} is still live")

if not channel_name:
    problems.append("missing email notification channel")

if problems:
    for line in problems:
        print(line)
    raise SystemExit(1)

print("no drift")
PY
}

for cmd in gcloud python3; do
	command -v "$cmd" >/dev/null 2>&1 || {
		echo "apply: $cmd not found" >&2
		exit 1
	}
done

for file in "$DASHBOARD_FILE" "$RETIRED_FILE"; do
	if [ ! -f "$file" ]; then
		echo "apply: missing $file" >&2
		exit 1
	fi
done

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

CHANNEL_NAME=$(gcloud beta monitoring channels list \
	--project="$PROJECT_ID" \
	--filter="type=\"email\" AND labels.email_address=\"${ALERT_EMAIL}\"" \
	--format='value(name)' \
	--limit=1)

if [ "$CHECK" -eq 1 ]; then
	say "Checking live monitoring in $PROJECT_ID against the repo definitions"
	mkdir -p "${TMP_DIR}/expected-metrics" "${TMP_DIR}/expected-policies"
	for metric_source in "$METRICS_DIR"/*.json; do
		render_definition "$metric_source" "${TMP_DIR}/expected-metrics/$(basename "$metric_source")"
	done
	for policy_source in "$POLICIES_DIR"/*.json; do
		render_definition "$policy_source" "${TMP_DIR}/expected-policies/$(basename "$policy_source")"
	done
	gcloud logging metrics list --project="$PROJECT_ID" --format=json > "${TMP_DIR}/live-metrics.json"
	gcloud monitoring policies list --project="$PROJECT_ID" --format=json > "${TMP_DIR}/live-policies.json"
	gcloud monitoring dashboards list --project="$PROJECT_ID" --format=json > "${TMP_DIR}/live-dashboards.json"
	if check_drift; then
		ok "no drift"
		exit 0
	fi
	exit 1
fi

say "Ensuring Monitoring and Logging APIs are enabled in $PROJECT_ID"
gcloud services enable \
	monitoring.googleapis.com \
	logging.googleapis.com \
	--project="$PROJECT_ID" \
	--quiet

say "Ensuring email notification channel for $ALERT_EMAIL"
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
DASHBOARD_DISPLAY_NAME=$(json_field "$DASHBOARD_FILE" displayName)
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

delete_retired_items() {
	local names
	local name
	local existing

	names=$(retired_names metrics)
	if [ -n "$names" ]; then
		say "Deleting retired metrics from $RETIRED_FILE"
		while IFS= read -r name; do
			[ -n "$name" ] || continue
			if gcloud logging metrics describe "$name" --project="$PROJECT_ID" >/dev/null 2>&1; then
				gcloud logging metrics delete "$name" --project="$PROJECT_ID" --quiet
				ok "deleted retired metric: $name"
			fi
		done <<< "$names"
	fi

	names=$(retired_names policies)
	if [ -n "$names" ]; then
		say "Deleting retired alert policies from $RETIRED_FILE"
		gcloud monitoring policies list \
			--project="$PROJECT_ID" \
			--format=json > "${TMP_DIR}/retired-live-policies.json"
		while IFS= read -r name; do
			[ -n "$name" ] || continue
			existing=$(find_resource_by_display_name "${TMP_DIR}/retired-live-policies.json" "$name")
			if [ -n "$existing" ]; then
				gcloud monitoring policies delete "$existing" \
					--project="$PROJECT_ID" \
					--quiet >/dev/null
				ok "deleted retired policy: $name"
			fi
		done <<< "$names"
	fi

	names=$(retired_names dashboards)
	if [ -n "$names" ]; then
		say "Deleting retired dashboards from $RETIRED_FILE"
		gcloud monitoring dashboards list \
			--project="$PROJECT_ID" \
			--format=json > "${TMP_DIR}/retired-live-dashboards.json"
		while IFS= read -r name; do
			[ -n "$name" ] || continue
			existing=$(find_resource_by_display_name "${TMP_DIR}/retired-live-dashboards.json" "$name")
			if [ -n "$existing" ]; then
				gcloud monitoring dashboards delete "$existing" \
					--project="$PROJECT_ID" \
					--quiet >/dev/null
				ok "deleted retired dashboard: $name"
			fi
		done <<< "$names"
	fi
}

delete_retired_items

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
