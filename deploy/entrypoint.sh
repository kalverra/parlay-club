#!/bin/sh
# Restore the database from its replica, then run the server under Litestream.
set -eu

: "${DB_PATH:=/data/parlay.db}"
: "${LITESTREAM_BUCKET:=}"

if [ -z "${LITESTREAM_REPLICA_URL:-}" ]; then
	if [ -z "$LITESTREAM_BUCKET" ]; then
		echo "entrypoint: set LITESTREAM_BUCKET or LITESTREAM_REPLICA_URL" >&2
		exit 1
	fi
	LITESTREAM_REPLICA_URL="gs://${LITESTREAM_BUCKET}/parlay.db"
fi

export DB_PATH LITESTREAM_REPLICA_URL

release_lease() {
	case "$LITESTREAM_REPLICA_URL" in
		gs://*) /app/server -lease-release || true ;;
	esac
}

case "$LITESTREAM_REPLICA_URL" in
	gs://*) /app/server -lease-acquire ;;
esac

# -if-db-not-exists keeps a warm instance's database. -if-replica-exists lets a
# first boot start with an empty replica. -integrity-check makes a corrupt
# restore fail the boot instead of serving a database that answers 500s.
#
# A restored database has no local WAL, so Litestream cannot prove WAL
# continuity and the first replicate pass writes one full-database L0 snapshot.
# `replicate -restore-if-db-not-exists` does the same and skips the integrity
# check, so keep this explicit restore.
if ! litestream restore \
	-if-db-not-exists \
	-if-replica-exists \
	-integrity-check quick \
	-config /etc/litestream.yml \
	"$DB_PATH"; then
	release_lease
	exit 1
fi

litestream replicate -config /etc/litestream.yml -exec /app/server &
LITESTREAM_PID=$!

shutdown_requested=0
trap 'shutdown_requested=1; kill -TERM "$LITESTREAM_PID" 2>/dev/null || true' TERM INT
status=0
while :; do
	if wait "$LITESTREAM_PID"; then
		status=0
		break
	else
		status=$?
	fi
	if [ "$shutdown_requested" -eq 1 ] && kill -0 "$LITESTREAM_PID" 2>/dev/null; then
		shutdown_requested=0
		continue
	fi
	break
done
release_lease
exit "$status"
