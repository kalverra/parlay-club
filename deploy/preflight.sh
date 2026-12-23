#!/usr/bin/env bash
# Pre-flight GCP resources and optional secrets before building the deploy image.
#
# Required env: PROJECT, REGION, AR_REPO, BUCKET
# Optional env: GITHUB_ENV (when set, writes MOUNT_<SECRET>=true for populated optional secrets)
set -euo pipefail

: "${PROJECT:?PROJECT is required}"
: "${REGION:?REGION is required}"
: "${AR_REPO:?AR_REPO is required}"
: "${BUCKET:?BUCKET is required}"

REQUIRED_SECRETS=(
	session-key
	google-client-id
	google-client-secret
	odds-api-key
	the-odds-api-key
)

OPTIONAL_SECRETS=(
	github-token
	prefill-token
	vapid-public-key
	vapid-private-key
	reminder-token
	refresh-token
)

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT

(
	if ! gcloud artifacts repositories describe "$AR_REPO" \
		--project "$PROJECT" --location "$REGION" >/dev/null 2>&1; then
		echo "::error::Artifact Registry repo $AR_REPO is missing in $REGION; run deploy/setup.sh" >"$tmpdir/err-ar"
	fi
) &

(
	if ! gcloud storage buckets describe "gs://$BUCKET" --project "$PROJECT" >/dev/null 2>&1; then
		echo "::error::Litestream bucket gs://$BUCKET is missing; run deploy/setup.sh" >"$tmpdir/err-bucket"
	fi
) &

for secret in "${REQUIRED_SECRETS[@]}"; do
	(
		if ! versions=$(gcloud secrets versions list "$secret" \
			--project "$PROJECT" \
			--filter='state=ENABLED' \
			--limit=1 \
			--format='value(name)' 2>&1); then
			echo "::error::cannot read secret $secret; run deploy/setup.sh to create it and grant roles/secretmanager.viewer: $versions" >"$tmpdir/err-$secret"
		elif [ -z "$versions" ]; then
			echo "::error::secret $secret has no ENABLED version; add one (see docs/guides/gcp-setup.md)" >"$tmpdir/err-$secret"
		fi
	) &
done

# Optional secrets are mounted only when someone added a version; an empty
# secret would fail the Cloud Run revision at boot.
for secret in "${OPTIONAL_SECRETS[@]}"; do
	(
		if versions=$(gcloud secrets versions list "$secret" \
			--project "$PROJECT" \
			--filter='state=ENABLED' \
			--limit=1 \
			--format='value(name)' 2>/dev/null) && [ -n "$versions" ]; then
			echo "true" >"$tmpdir/opt-$secret"
		fi
	) &
done

wait

for secret in "${OPTIONAL_SECRETS[@]}"; do
	if [ -f "$tmpdir/opt-$secret" ] && [ -n "${GITHUB_ENV:-}" ]; then
		name=$(echo "$secret" | tr '[:lower:]-' '[:upper:]_')
		echo "MOUNT_$name=true" >>"$GITHUB_ENV"
	fi
done

if [ -f "$tmpdir/opt-github-token" ]; then
	echo "github-token has an ENABLED version; bug reports will open GitHub issues"
else
	echo "::notice::github-token has no ENABLED version; bug reports stay in SQLite"
fi

if [ -f "$tmpdir/opt-prefill-token" ]; then
	echo "prefill-token has an ENABLED version; POST /internal/prefill will be enabled"
else
	echo "::notice::prefill-token has no ENABLED version; POST /internal/prefill stays disabled (404)"
fi

if [ -f "$tmpdir/opt-vapid-public-key" ] && [ -f "$tmpdir/opt-vapid-private-key" ]; then
	echo "the VAPID pair has ENABLED versions; Web Push will be enabled"
elif [ -f "$tmpdir/opt-vapid-public-key" ] || [ -f "$tmpdir/opt-vapid-private-key" ]; then
	echo "::warning::only one VAPID secret has an ENABLED version; Web Push stays off until both do"
else
	echo "::notice::no VAPID secrets with an ENABLED version; Web Push stays off"
fi

if [ -f "$tmpdir/opt-reminder-token" ]; then
	echo "reminder-token has an ENABLED version; kickoff reminders are on when REMINDER_QUEUE is set"
else
	echo "::notice::reminder-token has no ENABLED version; kickoff reminders stay off"
fi

if [ -f "$tmpdir/opt-refresh-token" ]; then
	echo "refresh-token has an ENABLED version; POST /internal/refresh will be enabled (uses REFRESH_QUEUE or REMINDER_QUEUE)"
else
	echo "::notice::refresh-token has no ENABLED version; POST /internal/refresh stays disabled (404) and refreshes run in-process"
fi

failed=0
for errfile in "$tmpdir"/err-*; do
	if [ -f "$errfile" ]; then
		cat "$errfile"
		failed=1
	fi
done

if [ "$failed" -ne 0 ]; then
	exit 1
fi
