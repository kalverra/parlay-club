#!/bin/sh
# Download a verified production backup and build the before, during, and after
# clone stages for one week.
#
# Usage: scripts/prod-clone.sh [YYYY-MM-DD] [WEEK_ID]
#
# With no date it takes the newest nightly backup. The backup is verified before
# it is used, the clone stages land under data/prod-clone/ (gitignored), and
# nothing here writes to production.
set -eu

bucket="${LITESTREAM_BUCKET:-parlay-club-parlay-litestream-east1}"
root="data/prod-clone"
week="${2:-2026216}"
date="${1:-}"

if [ -z "$date" ]; then
	date=$(
		gcloud storage ls "gs://$bucket/backups/" |
			grep -o 'parlay-[0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\}\.db$' |
			sort |
			tail -1 |
			sed 's/^parlay-//; s/\.db$//'
	)
	if [ -z "$date" ]; then
		echo "prod-clone: no dated backup found in gs://$bucket/backups/" >&2
		exit 1
	fi
fi

source_db="$root/prod-$date.db"
mkdir -p "$root"

if [ ! -f "$source_db" ]; then
	echo "prod-clone: downloading gs://$bucket/backups/parlay-$date.db"
	gcloud storage cp "gs://$bucket/backups/parlay-$date.db" "$source_db"
fi

check=$(sqlite3 "$source_db" 'PRAGMA integrity_check;')
if [ "$check" != "ok" ]; then
	echo "prod-clone: $source_db failed its integrity check: $check" >&2
	exit 1
fi

echo "prod-clone: building week $week from $source_db"
go run ./cmd/prodclone -src "$source_db" -week "$week" -out "$root/week-$week"

echo
echo "prod-clone: serve a stage with"
echo "  mise run clone-serve STAGE=during WEEK=$week"
