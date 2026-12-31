#!/bin/sh
# Generate the local market-wide eval report from the newest verified prod
# backup.
#
# Usage: scripts/eval-report.sh [YYYY-MM-DD]
#
# With no date it takes the newest nightly backup. The backup is verified before
# it is used, and the snapshot lands at data/market-eval.json (gitignored).
set -eu

bucket="${LITESTREAM_BUCKET:-parlay-club-parlay-litestream-east1}"
root="data/prod-clone"
out="data/market-eval.json"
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
		echo "eval-report: no dated backup found in gs://$bucket/backups/" >&2
		exit 1
	fi
fi

source_db="$root/prod-$date.db"
mkdir -p "$root"

if [ ! -f "$source_db" ]; then
	echo "eval-report: downloading gs://$bucket/backups/parlay-$date.db"
	gcloud storage cp "gs://$bucket/backups/parlay-$date.db" "$source_db"
fi

check=$(sqlite3 "$source_db" 'PRAGMA integrity_check;')
if [ "$check" != "ok" ]; then
	echo "eval-report: $source_db failed its integrity check: $check" >&2
	exit 1
fi

echo "eval-report: computing the market-wide eval from $source_db"
# The downloaded backup predates the migrations in this checkout, and eval reads
# it read-only, so migrate a throwaway copy first. The cached download stays
# exactly as it came out of the bucket.
seeded="$root/eval-$date.db"
cp "$source_db" "$seeded"
go run ./cmd/migrate --db "$seeded"
go run ./cmd/eval --db "$seeded" --format snapshot --out "$out"

echo
echo "eval-report: wrote $out"
echo "  EVAL_REPORT_FILE=$out mise run dev"
