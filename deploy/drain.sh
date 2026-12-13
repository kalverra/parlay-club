#!/usr/bin/env bash
# Scale the active Cloud Run service to 0 and wait for the old instance to
# finish its final Litestream sync and release writer.lock.
#
# Required env: SERVICE, PROJECT, REGION, BUCKET
# Optional env: REPLICA_URL
set -euo pipefail

: "${SERVICE:?SERVICE is required}"
: "${PROJECT:?PROJECT is required}"
: "${REGION:?REGION is required}"
: "${BUCKET:?BUCKET is required}"

if ! gcloud run services describe "$SERVICE" \
	--project "$PROJECT" --region "$REGION" >/dev/null 2>&1; then
	echo "service does not exist yet; nothing to drain"
	exit 0
fi

# Use --async so a failed latestCreatedRevisionName from a prior deploy does
# not block scaling the active revision to 0; the loop below waits for
# writer.lock to be released.
gcloud run services update "$SERVICE" \
	--project "$PROJECT" --region "$REGION" \
	--scaling=0 \
	--async

replica="${REPLICA_URL:-gs://$BUCKET/parlay.db}"
lock_url="${replica%/}/writer.lock"
drain_url="${replica%/}/drain.req"
if [[ "$lock_url" != gs://* ]]; then
	sleep 25
	exit 0
fi

# Cloud Run waits for in-flight HTTP requests (such as an open live SSE stream)
# before sending SIGTERM. Write drain.req once if writer.lock is held so the
# active instance closes SSE streams and exits gracefully on its next 15s lease
# tick instead of waiting up to liveDeadline (15m).
#
# Require two consecutive not-found reads before treating writer.lock as
# released: gcloud storage cat fetches metadata then downloads that generation,
# which can return a transient 404 if the active instance renews writer.lock
# between the two calls.
deadline=$((SECONDS + 240))
drain_sent=0
missing_count=0
while [ "$SECONDS" -lt "$deadline" ]; do
	if ! lock_json=$(gcloud storage cat "$lock_url" 2>&1); then
		if grep -qiE 'not found|no urls matched|matched no objects|404' <<<"$lock_json"; then
			missing_count=$((missing_count + 1))
			if [ "$missing_count" -ge 2 ]; then
				echo "writer lease released"
				sleep 2
				exit 0
			fi
			sleep 2
			continue
		fi
		missing_count=0
		echo "warning: failed to read $lock_url: $lock_json"
		sleep 3
		continue
	fi
	missing_count=0

	if expired=$(python3 -c '
import datetime, json, sys
exp_str = json.load(sys.stdin).get("expires_at", "")
if not exp_str:
    sys.exit(1)
exp = datetime.datetime.fromisoformat(exp_str.replace("Z", "+00:00"))
if exp <= datetime.datetime.now(datetime.timezone.utc):
    print(exp_str)
    sys.exit(0)
sys.exit(1)
' <<<"$lock_json" 2>/dev/null); then
		echo "writer lease expired ($expired)"
		exit 0
	fi

	if [ "$drain_sent" -eq 0 ]; then
		if ! gcloud storage ls "$drain_url" >/dev/null 2>&1; then
			echo "requesting graceful drain via $drain_url"
			printf '{"requested_at":"%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" |
				gcloud storage cp - "$drain_url" >/dev/null 2>&1 || true
		fi
		drain_sent=1
	fi

	echo "waiting for old revision to release writer lease..."
	sleep 3
done

echo "::error::old revision still holds $lock_url after 240s"
exit 1
