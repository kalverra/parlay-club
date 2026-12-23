#!/usr/bin/env bash
# Deploy a built image to Cloud Run, restore auto-scaling after traffic shifts,
# and verify /readyz.
#
# Required env: SERVICE, PROJECT, REGION, IMAGE, RUNTIME_SA, BUCKET, REPO
# Optional env: REPLICA_URL, BASE_URL_VAR, REMINDER_QUEUE, REFRESH_QUEUE,
#               MOUNT_GITHUB_TOKEN, MOUNT_PREFILL_TOKEN,
#               MOUNT_VAPID_PUBLIC_KEY, MOUNT_VAPID_PRIVATE_KEY,
#               MOUNT_REMINDER_TOKEN, MOUNT_REFRESH_TOKEN, GITHUB_STEP_SUMMARY
set -euo pipefail

: "${SERVICE:?SERVICE is required}"
: "${PROJECT:?PROJECT is required}"
: "${REGION:?REGION is required}"
: "${IMAGE:?IMAGE is required}"
: "${RUNTIME_SA:?RUNTIME_SA is required}"
: "${BUCKET:?BUCKET is required}"
: "${REPO:?REPO is required}"

service_url() {
	gcloud run services describe "$SERVICE" \
		--project "$PROJECT" --region "$REGION" \
		--format='value(status.url)' 2>/dev/null || true
}

run_deploy() {
	local base_url="$1"
	local env_vars="APP_ENV=prod,DB_PATH=/data/parlay.db,LITESTREAM_BUCKET=$BUCKET,GITHUB_REPO=$REPO"
	if [ -n "$base_url" ]; then
		env_vars="$env_vars,BASE_URL=$base_url"
	fi
	if [ -n "${REPLICA_URL:-}" ]; then
		env_vars="$env_vars,LITESTREAM_REPLICA_URL=$REPLICA_URL"
	fi
	if [ -n "${REMINDER_QUEUE:-}" ]; then
		env_vars="$env_vars,REMINDER_QUEUE=$REMINDER_QUEUE"
	fi
	if [ -n "${REFRESH_QUEUE:-}" ]; then
		env_vars="$env_vars,REFRESH_QUEUE=$REFRESH_QUEUE"
	fi

	local secrets="SESSION_KEY=session-key:latest,GOOGLE_CLIENT_ID=google-client-id:latest,GOOGLE_CLIENT_SECRET=google-client-secret:latest,ODDS_API_KEY=odds-api-key:latest,THE_ODDS_API_KEY=the-odds-api-key:latest"
	if [ "${MOUNT_GITHUB_TOKEN:-}" = "true" ]; then
		secrets="$secrets,GITHUB_TOKEN=github-token:latest"
	fi
	if [ "${MOUNT_PREFILL_TOKEN:-}" = "true" ]; then
		secrets="$secrets,PREFILL_TOKEN=prefill-token:latest"
	fi
	if [ "${MOUNT_VAPID_PUBLIC_KEY:-}" = "true" ]; then
		secrets="$secrets,VAPID_PUBLIC_KEY=vapid-public-key:latest"
	fi
	if [ "${MOUNT_VAPID_PRIVATE_KEY:-}" = "true" ]; then
		secrets="$secrets,VAPID_PRIVATE_KEY=vapid-private-key:latest"
	fi
	if [ "${MOUNT_REMINDER_TOKEN:-}" = "true" ]; then
		secrets="$secrets,REMINDER_TOKEN=reminder-token:latest"
	fi
	if [ "${MOUNT_REFRESH_TOKEN:-}" = "true" ]; then
		secrets="$secrets,REFRESH_TOKEN=refresh-token:latest"
	fi

	gcloud run deploy "$SERVICE" \
		--project "$PROJECT" \
		--region "$REGION" \
		--image "$IMAGE" \
		--min-instances 0 \
		--max-instances 1 \
		--concurrency 80 \
		--cpu 1 \
		--memory 1Gi \
		--execution-environment=gen2 \
		--timeout 3600 \
		--cpu-boost \
		--scaling=0 \
		--allow-unauthenticated \
		--service-account "$RUNTIME_SA" \
		--update-env-vars "$env_vars" \
		--set-secrets "$secrets"
}

# BASE_URL is required in prod and holds the service's own URL. On the very
# first deploy neither a repo variable nor a service exists yet.
BASE_URL="${BASE_URL_VAR:-}"
if [ -z "$BASE_URL" ]; then
	BASE_URL=$(service_url)
fi

if ! run_deploy "$BASE_URL"; then
	# The first revision could not boot without BASE_URL, but the service and
	# its URL now exist. Redeploy once with it. Never retry with the .run.app
	# URL when BASE_URL was already configured (e.g. a custom domain).
	if [ -n "$BASE_URL" ]; then
		exit 1
	fi
	URL=$(service_url)
	if [ -z "$URL" ]; then
		exit 1
	fi
	echo "::warning::first revision had no BASE_URL; retrying with $URL"
	BASE_URL="$URL"
	run_deploy "$BASE_URL"
fi

# Ensure 100% traffic points to the new revision (even if a prior rollback
# pinned traffic to an older revision), then restore automatic scaling.
gcloud run services update-traffic "$SERVICE" \
	--project "$PROJECT" --region "$REGION" \
	--to-latest
gcloud run services update "$SERVICE" \
	--project "$PROJECT" --region "$REGION" \
	--scaling=auto

URL=$(service_url)
if [ -z "$URL" ]; then
	echo "deploy: cannot read the service URL" >&2
	exit 1
fi

if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
	{
		echo "### Deployed"
		echo ""
		echo "- Image: \`$IMAGE\`"
		echo "- URL: $URL"
	} >>"$GITHUB_STEP_SUMMARY"
fi

# Prove the revision boots, not just that Cloud Run accepted it.
# Google Frontend reserves /healthz on *.run.app, so probe /readyz.
curl -fsS --retry 8 --retry-delay 3 --retry-all-errors "$URL/readyz" >/dev/null

if [ -z "${BASE_URL_VAR:-}" ]; then
	echo "::notice::set the BASE_URL repo variable to $URL so future deploys pass it without a retry"
fi
