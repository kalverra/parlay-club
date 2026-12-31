#!/usr/bin/env python3
"""On-demand 7-day GCP performance, API usage, and spend digest.

Queries Cloud Logging, Cloud Monitoring, and Cloud Storage using the active
`gcloud` access token (zero third-party dependencies).
"""

from __future__ import annotations

import argparse
import collections
import datetime as dt
import json
import math
import os
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from typing import Any
from zoneinfo import ZoneInfo

LOGGING_API = "https://logging.googleapis.com/v2/entries:list"
MONITORING_API = "https://monitoring.googleapis.com/v3/projects/{project}/timeSeries"
STORAGE_API = "https://storage.googleapis.com/storage/v1/b/{bucket}/o"

# Tier 1 (us-east1) Cloud Run & GCS Always Free monthly allowances and unit prices.
FREE_VCPU_SEC = 180_000.0
FREE_GIB_SEC = 360_000.0
FREE_GCS_BYTES = 5 * 1024**3
FREE_GCS_CLASS_A = 5_000.0
FREE_GCS_CLASS_B = 50_000.0

PRICE_VCPU_SEC = 0.00002400
PRICE_GIB_SEC = 0.00000250
PRICE_GCS_GB_MONTH = 0.020
PRICE_GCS_CLASS_A_PER_1K = 0.005
PRICE_GCS_CLASS_B_PER_1K = 0.0004

_SLIP_ID_RE = re.compile(r"(/slips/)\d+")
_GAME_ID_RE = re.compile(r"(/games/)\d+")
_LATENCY_RE = re.compile(r"^([0-9]+(?:\.[0-9]+)?)s$")

PAID_REFRESH_MESSAGES = (
    "refresh sync odds",
    "refresh enrich week lines",
    "refresh sync odds props",
    "refresh enrich game props",
)

REFRESH_ERROR_MESSAGES = (
    "refresh failed",
    "game-day prefill partial failure",
    "game-day prefill failed",
)

CLIENT_TIMING_MESSAGE = "client timing"
CLIENT_TIMING_MAX_MS = 120_000.0

# A page view or screen time line marks an account as active, matching the
# parlay_user_activity metric filter.
ENGAGEMENT_ACTIVITY_MESSAGES = ("page view", "screen time")
ENGAGEMENT_MAX_PAGES = 50
LOG_RETENTION_DAYS = 30
EASTERN = ZoneInfo("America/New_York")
_TIMESTAMP_RE = re.compile(
    r"^(?P<base>\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})"
    r"(?:\.(?P<frac>\d+))?"
    r"(?P<zone>Z|[+-]\d{2}:\d{2})$"
)

# CLIENT_TIMING_BASES mirrors clientTimingBases in internal/web/client_timing.go.
# An HTMX tap ends at the swap's paint; a full-page tap ends at FCP, or at DOM
# content loaded when the browser has no paint entry.
CLIENT_TIMING_BASES = {
    "htmx": ("swap-paint",),
    "navigation": ("fcp", "dcl"),
}

# CLIENT_TIMING_ROUTES mirrors clientTimingRoutes in internal/web/client_timing.go.
# The handler already refuses anything else, so a sample outside this list means
# the two have drifted; the digest drops it rather than inventing a label.
CLIENT_TIMING_ROUTES = frozenset(
    {
        "/",
        "/groups/{id}/week",
        "/record",
        "/record/parts/{part}",
        "/record/members/{id}",
        "/record/members/{id}/parts/{part}",
        "/build",
        "/games",
        "/games/{id}/props",
        "/players/{id}",
        "/slips/draft",
        "/slips/new",
        "/slips/new/games",
        "/slips/{id}",
        "/slips/{id}/pick",
        "/slips/{id}/pick/results",
        "/slips/{id}/pick/slate",
        "/slips/{id}/pick/detail",
        "/slips/{id}/pick/signals",
        "/slips/{id}/pick/signals/list",
        "/slips/{id}/pick/swap",
        "/slips/{id}/pick/dock",
        "/slips/{id}/pick/players/{id}",
        "/slips/{id}/tray",
        "/slips/{id}/panel",
        "/slips/{id}/pairs",
        "/slips/{id}/highlights",
        "/slips/{id}/export",
        "/slips/{id}/activity",
        "/slips/{id}/share-card",
        "/slips/{id}/wagers/me",
    }
)


def run_gcloud(args: list[str]) -> str:
    """Run a gcloud CLI command and return stripped stdout."""
    proc = subprocess.run(
        ["gcloud", *args],
        check=False,
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        msg = proc.stderr.strip() or proc.stdout.strip() or f"exit {proc.returncode}"
        raise RuntimeError(f"gcloud {' '.join(args)} failed: {msg}")
    return proc.stdout.strip()


def resolve_access_token() -> str:
    """Return an OAuth access token from env or gcloud."""
    for env_key in ("CLOUDSDK_AUTH_ACCESS_TOKEN", "GOOGLE_OAUTH_ACCESS_TOKEN"):
        val = os.environ.get(env_key, "").strip()
        if val:
            return val
    token = run_gcloud(["auth", "print-access-token"])
    if not token:
        raise RuntimeError("gcloud auth print-access-token returned empty output")
    return token


def resolve_project(cli_project: str | None) -> str:
    """Resolve the GCP project ID from CLI, env, or gcloud config."""
    if cli_project:
        return cli_project.removeprefix("projects/")
    for env_key in ("GCP_PROJECT", "GOOGLE_CLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT"):
        val = os.environ.get(env_key, "").strip()
        if val:
            return val.removeprefix("projects/")
    project = run_gcloud(["config", "get-value", "project"])
    if not project or project == "(unset)":
        raise RuntimeError("GCP project not set; pass --project or set GCP_PROJECT")
    return project.removeprefix("projects/")


def api_request(
    url: str,
    token: str,
    method: str = "GET",
    body: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """Perform an authenticated JSON HTTP request."""
    data = json.dumps(body).encode("utf-8") if body is not None else None
    headers = {
        "Authorization": f"Bearer {token}",
        "Accept": "application/json",
    }
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {url} -> HTTP {exc.code}: {detail}") from exc


def fetch_log_entries(
    project: str,
    token: str,
    log_filter: str,
    max_pages: int = 10,
    truncated: list[bool] | None = None,
) -> list[dict[str, Any]]:
    """Query Cloud Logging entries:list with pagination.

    When the page budget runs out with entries left, append True to truncated.
    """
    entries: list[dict[str, Any]] = []
    page_token: str | None = None
    for _ in range(max_pages):
        payload: dict[str, Any] = {
            "resourceNames": [f"projects/{project}"],
            "filter": log_filter,
            "orderBy": "timestamp desc",
            "pageSize": 1000,
        }
        if page_token:
            payload["pageToken"] = page_token
        resp = api_request(LOGGING_API, token, method="POST", body=payload)
        entries.extend(resp.get("entries", []))
        page_token = resp.get("nextPageToken")
        if not page_token:
            break
    if page_token and truncated is not None:
        truncated.append(True)
    return entries


def fetch_time_series(
    project: str,
    token: str,
    metric_filter: str,
    start_iso: str,
    end_iso: str,
    alignment_seconds: int = 86400,
    aligner: str = "ALIGN_SUM",
) -> list[dict[str, Any]]:
    """Query Cloud Monitoring projects.timeSeries.list."""
    params = urllib.parse.urlencode(
        {
            "filter": metric_filter,
            "interval.startTime": start_iso,
            "interval.endTime": end_iso,
            "aggregation.alignmentPeriod": f"{alignment_seconds}s",
            "aggregation.perSeriesAligner": aligner,
            "view": "FULL",
        }
    )
    url = MONITORING_API.format(project=urllib.parse.quote(project)) + f"?{params}"
    series: list[dict[str, Any]] = []
    while True:
        resp = api_request(url, token)
        series.extend(resp.get("timeSeries", []))
        page_token = resp.get("nextPageToken")
        if not page_token:
            break
        url = (
            MONITORING_API.format(project=urllib.parse.quote(project))
            + f"?{params}&pageToken={urllib.parse.quote(page_token)}"
        )
    return series


def fetch_bucket_objects(
    bucket: str,
    token: str,
    max_pages: int = 5,
) -> list[dict[str, Any]]:
    """List objects in a GCS bucket for Litestream snapshot/size inspection."""
    items: list[dict[str, Any]] = []
    page_token: str | None = None
    base = STORAGE_API.format(bucket=urllib.parse.quote(bucket))
    for _ in range(max_pages):
        query: dict[str, str] = {
            "fields": "items(name,size,updated),nextPageToken",
            "maxResults": "1000",
        }
        if page_token:
            query["pageToken"] = page_token
        url = f"{base}?{urllib.parse.urlencode(query)}"
        resp = api_request(url, token)
        items.extend(resp.get("items", []))
        page_token = resp.get("nextPageToken")
        if not page_token:
            break
    return items


def normalize_route(raw_url: str) -> str:
    """Normalize dynamic IDs in a request URL path for route aggregation."""
    parsed = urllib.parse.urlparse(raw_url)
    path = parsed.path or "/"
    path = _SLIP_ID_RE.sub(r"\1{id}", path)
    path = _GAME_ID_RE.sub(r"\1{id}", path)
    return path


def parse_latency_ms(raw: str | float | int | None) -> float | None:
    """Parse Cloud Run protobuf duration string (e.g. '0.1234s') to ms."""
    if raw is None:
        return None
    if isinstance(raw, (int, float)):
        return float(raw)
    m = _LATENCY_RE.match(str(raw).strip())
    if not m:
        return None
    return float(m.group(1)) * 1000.0


def percentile(sorted_vals: list[float], pct: float) -> float:
    """Compute linear-interpolated percentile on a non-empty sorted list."""
    if not sorted_vals:
        return 0.0
    if len(sorted_vals) == 1:
        return sorted_vals[0]
    rank = (pct / 100.0) * (len(sorted_vals) - 1)
    lo = math.floor(rank)
    hi = math.ceil(rank)
    if lo == hi:
        return sorted_vals[lo]
    frac = rank - lo
    return sorted_vals[lo] + frac * (sorted_vals[hi] - sorted_vals[lo])


def analyze_request_logs(entries: list[dict[str, Any]]) -> dict[str, Any]:
    """Aggregate route latency, response size, and 4xx/5xx counts."""
    latencies_by_route: dict[str, list[float]] = collections.defaultdict(list)
    bytes_by_route: dict[str, int] = collections.defaultdict(int)
    status_4xx = 0
    status_5xx = 0
    total_requests = 0
    sse_requests = 0

    for entry in entries:
        http_req = entry.get("httpRequest") or {}
        if not http_req:
            continue
        total_requests += 1
        status = int(http_req.get("status") or 0)
        if 400 <= status < 500:
            status_4xx += 1
        elif 500 <= status < 600:
            status_5xx += 1

        route = normalize_route(str(http_req.get("requestUrl") or "/"))
        resp_size = int(http_req.get("responseSize") or 0)
        bytes_by_route[route] += resp_size

        if route.endswith("/events"):
            sse_requests += 1
            continue

        lat_ms = parse_latency_ms(http_req.get("latency"))
        if lat_ms is not None:
            latencies_by_route[route].append(lat_ms)

    route_stats: list[dict[str, Any]] = []
    for route, vals in latencies_by_route.items():
        vals_sorted = sorted(vals)
        route_stats.append(
            {
                "route": route,
                "count": len(vals_sorted),
                "p50_ms": round(percentile(vals_sorted, 50), 1),
                "p95_ms": round(percentile(vals_sorted, 95), 1),
                "max_ms": round(vals_sorted[-1], 1),
                "resp_mb": round(bytes_by_route[route] / (1024 * 1024), 3),
            }
        )

    route_stats.sort(key=lambda r: (r["p95_ms"], r["max_ms"]), reverse=True)
    return {
        "total_requests": total_requests,
        "sse_requests": sse_requests,
        "status_4xx": status_4xx,
        "status_5xx": status_5xx,
        "top_slow_routes": route_stats[:10],
    }


def analyze_app_logs(entries: list[dict[str, Any]]) -> dict[str, Any]:
    """Aggregate slow sqlite, cold start listening logs, and paid API refreshes."""
    slow_sqlite: collections.Counter[str] = collections.Counter()
    paid_calls: collections.Counter[str] = collections.Counter()
    refresh_errors: collections.Counter[str] = collections.Counter()
    boot_count = 0

    for entry in entries:
        payload = entry.get("jsonPayload") or {}
        msg = str(payload.get("message") or "")
        if not msg:
            continue
        if msg == "listening":
            boot_count += 1
        elif msg.startswith("slow sqlite"):
            slow_sqlite[msg] += 1
        elif msg in PAID_REFRESH_MESSAGES:
            paid_calls[msg] += 1
        elif msg in REFRESH_ERROR_MESSAGES:
            refresh_errors[msg] += 1

    return {
        "boot_count": boot_count,
        "slow_sqlite_total": sum(slow_sqlite.values()),
        "slow_sqlite_by_type": dict(slow_sqlite),
        "paid_api_calls_total": sum(paid_calls.values()),
        "paid_api_calls_by_type": dict(paid_calls),
        "refresh_errors_total": sum(refresh_errors.values()),
        "refresh_errors_by_type": dict(refresh_errors),
    }


def parse_client_timing_ms(value: Any) -> float | None:
    """Parse one beacon measurement, refusing bools, strings, and out-of-range values."""
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return None
    num = float(value)
    if not math.isfinite(num) or num < 0 or num > CLIENT_TIMING_MAX_MS:
        return None
    return num


def analyze_client_timing(entries: list[dict[str, Any]]) -> dict[str, Any]:
    """Aggregate browser tap samples by kind, canonical route, and basis.

    This stays apart from request latency: the beacon's own HTTP request is a
    different measurement, and its Debug log never matches the sample message.
    """
    durations: dict[tuple[str, str, str], list[float]] = collections.defaultdict(list)
    rejected = 0

    for entry in entries:
        payload = entry.get("jsonPayload") or {}
        if str(payload.get("message") or "") != CLIENT_TIMING_MESSAGE:
            continue
        kind = str(payload.get("kind") or "")
        route = str(payload.get("route") or "")
        basis = str(payload.get("basis") or "")
        duration = parse_client_timing_ms(payload.get("duration_ms"))
        if (
            duration is None
            or basis not in CLIENT_TIMING_BASES.get(kind, ())
            or route not in CLIENT_TIMING_ROUTES
        ):
            rejected += 1
            continue
        durations[(kind, route, basis)].append(duration)

    rows: list[dict[str, Any]] = []
    for (kind, route, basis), vals in durations.items():
        vals_sorted = sorted(vals)
        rows.append(
            {
                "kind": kind,
                "route": route,
                "basis": basis,
                "count": len(vals_sorted),
                "p50_ms": round(percentile(vals_sorted, 50), 1),
                "p95_ms": round(percentile(vals_sorted, 95), 1),
                "max_ms": round(vals_sorted[-1], 1),
            }
        )

    rows.sort(key=lambda r: (r["p95_ms"], r["max_ms"], r["route"]), reverse=True)
    return {
        "total_samples": sum(r["count"] for r in rows),
        "rejected_samples": rejected,
        "by_route": rows,
    }


def parse_eastern_timestamp(value: Any) -> dt.datetime | None:
    """Parse a Cloud Logging RFC3339 timestamp and convert it to Eastern time."""
    if not isinstance(value, str):
        return None
    match = _TIMESTAMP_RE.match(value.strip())
    if not match:
        return None
    frac = (match.group("frac") or "")[:6].ljust(6, "0")
    zone = "+00:00" if match.group("zone") == "Z" else match.group("zone")
    stamp = f"{match.group('base')}.{frac}{zone}"
    try:
        parsed = dt.datetime.fromisoformat(stamp)
    except ValueError:
        return None
    return parsed.astimezone(EASTERN)


def engagement_window_start(now: dt.datetime, days: int) -> dt.datetime:
    """Return where the engagement query starts.

    It covers the current Eastern month and ISO week, or --days when that is
    longer, and never reaches past log retention.
    """
    today = now.astimezone(EASTERN).date()
    calendar_start = min(
        today.replace(day=1), today - dt.timedelta(days=today.weekday())
    )
    start = min(eastern_midnight(calendar_start), now - dt.timedelta(days=days))
    return max(start, now - dt.timedelta(days=LOG_RETENTION_DAYS))


def eastern_midnight(date: dt.date) -> dt.datetime:
    """Return the UTC instant an Eastern calendar day begins."""
    local = dt.datetime.combine(date, dt.time(), tzinfo=EASTERN)
    return local.astimezone(dt.timezone.utc)


def period_coverage(
    first: dt.date,
    after: dt.date,
    window_start: dt.datetime | None,
    window_end: dt.datetime | None,
) -> str:
    """Say how much of the period [first, after) the log window holds."""
    if window_start is None or window_end is None:
        return "partial"
    if eastern_midnight(first) < window_start:
        return "partial"
    if eastern_midnight(after) > window_end:
        return "so far"
    return "complete"


def analyze_signed_in_users(
    entries: list[dict[str, Any]],
    window_start: dt.datetime | None = None,
    window_end: dt.datetime | None = None,
    truncated: bool = False,
) -> dict[str, Any]:
    """Count distinct accounts per Eastern calendar day, ISO week, and month.

    Each row carries its coverage, so a period the window cuts off is never
    read as a full count. A truncated query keeps only the newest entries, so
    the window then starts at the oldest one returned.
    """
    daily: dict[dt.date, set[str]] = collections.defaultdict(set)
    weekly: dict[dt.date, set[str]] = collections.defaultdict(set)
    monthly: dict[dt.date, set[str]] = collections.defaultdict(set)
    accounts: set[str] = set()
    oldest: dt.datetime | None = None
    rejected = 0

    for entry in entries:
        timestamp = parse_eastern_timestamp(entry.get("timestamp"))
        if timestamp is not None and (oldest is None or timestamp < oldest):
            oldest = timestamp
        payload = entry.get("jsonPayload") or {}
        if str(payload.get("message") or "") not in ENGAGEMENT_ACTIVITY_MESSAGES:
            continue
        raw_account = payload.get("user_id")
        if (
            timestamp is None
            or raw_account is None
            or isinstance(raw_account, bool)
            or (isinstance(raw_account, str) and not raw_account.strip())
        ):
            rejected += 1
            continue
        if isinstance(raw_account, float) and raw_account.is_integer():
            raw_account = int(raw_account)
        account = str(raw_account)
        accounts.add(account)
        date = timestamp.date()
        daily[date].add(account)
        weekly[date - dt.timedelta(days=date.weekday())].add(account)
        monthly[date.replace(day=1)].add(account)

    if truncated:
        window_start = oldest.astimezone(dt.timezone.utc) if oldest else None

    def rows(
        key: str,
        periods: dict[dt.date, set[str]],
        label: Any,
        following: Any,
    ) -> list[dict[str, Any]]:
        return [
            {
                key: label(first),
                "users": len(ids),
                "coverage": period_coverage(
                    first, following(first), window_start, window_end
                ),
            }
            for first, ids in sorted(periods.items())
        ]

    def week_label(monday: dt.date) -> str:
        iso = monday.isocalendar()
        return f"{iso.year}-W{iso.week:02d}"

    since = window_start.astimezone(EASTERN).date() if window_start else None

    return {
        "since": since.isoformat() if since else None,
        "distinct_users": len(accounts),
        "rejected_entries": rejected,
        "truncated": truncated,
        "daily": rows(
            "date", daily, dt.date.isoformat, lambda d: d + dt.timedelta(days=1)
        ),
        "weekly": rows(
            "week", weekly, week_label, lambda d: d + dt.timedelta(days=7)
        ),
        "monthly": rows(
            "month",
            monthly,
            lambda d: d.strftime("%Y-%m"),
            lambda d: (d + dt.timedelta(days=32)).replace(day=1),
        ),
    }


def sum_time_series_int_or_double(series: list[dict[str, Any]]) -> float:
    """Sum scalar point values across Cloud Monitoring time series."""
    total = 0.0
    for ts in series:
        for pt in ts.get("points", []):
            val = pt.get("value", {})
            if "doubleValue" in val:
                total += float(val["doubleValue"])
            elif "int64Value" in val:
                total += float(val["int64Value"])
    return total


def latest_time_series_value(series: list[dict[str, Any]]) -> float:
    """Return the most recent scalar point value across time series."""
    latest_val = 0.0
    latest_ts = ""
    for ts in series:
        for pt in ts.get("points", []):
            end_time = str(pt.get("interval", {}).get("endTime", ""))
            val = pt.get("value", {})
            num = 0.0
            if "doubleValue" in val:
                num = float(val["doubleValue"])
            elif "int64Value" in val:
                num = float(val["int64Value"])
            if end_time >= latest_ts:
                latest_ts = end_time
                latest_val = num
    return latest_val


def analyze_startup_series(series: list[dict[str, Any]]) -> dict[str, Any]:
    """Count cold starts from Cloud Monitoring startup_latencies distribution."""
    count = 0
    max_mean_ms = 0.0
    for ts in series:
        for pt in ts.get("points", []):
            dist = pt.get("value", {}).get("distributionValue")
            if not dist:
                continue
            count += int(dist.get("count") or 0)
            mean_ms = float(dist.get("mean") or 0.0)
            if mean_ms > max_mean_ms:
                max_mean_ms = mean_ms
    return {"cold_starts": count, "max_mean_ms": round(max_mean_ms, 1)}


def analyze_gcs_objects(items: list[dict[str, Any]]) -> dict[str, Any]:
    """Summarize GCS bucket objects and latest Litestream snapshot/LTX file."""
    total_bytes = 0
    latest_ltx: dict[str, Any] | None = None
    largest_obj: dict[str, Any] | None = None

    for item in items:
        size = int(item.get("size") or 0)
        name = str(item.get("name") or "")
        updated = str(item.get("updated") or "")
        total_bytes += size

        if largest_obj is None or size > largest_obj["size"]:
            largest_obj = {"name": name, "size": size, "updated": updated}

        if name.endswith(".ltx") or "snapshot" in name or name.endswith(".db"):
            if latest_ltx is None or updated > latest_ltx["updated"]:
                latest_ltx = {"name": name, "size": size, "updated": updated}

    return {
        "object_count": len(items),
        "total_mb": round(total_bytes / (1024 * 1024), 2),
        "latest_snapshot": latest_ltx,
        "largest_object": largest_obj,
    }


def estimate_monthly_spend(
    *,
    days: int,
    billable_instance_sec: float,
    vcpu: float,
    memory_gib: float,
    gcs_bytes: float,
    gcs_class_a_ops: float,
    gcs_class_b_ops: float,
) -> dict[str, Any]:
    """Extrapolate 7-day usage to 30-day month and estimate USD spend above free tier."""
    scale = 30.0 / max(days, 1)
    proj_vcpu_sec = billable_instance_sec * vcpu * scale
    proj_gib_sec = billable_instance_sec * memory_gib * scale
    proj_class_a = gcs_class_a_ops * scale
    proj_class_b = gcs_class_b_ops * scale

    vcpu_cost = max(0.0, proj_vcpu_sec - FREE_VCPU_SEC) * PRICE_VCPU_SEC
    gib_cost = max(0.0, proj_gib_sec - FREE_GIB_SEC) * PRICE_GIB_SEC
    gcs_gb_over = max(0.0, gcs_bytes - FREE_GCS_BYTES) / (1024**3)
    gcs_storage_cost = gcs_gb_over * PRICE_GCS_GB_MONTH
    gcs_a_cost = max(0.0, proj_class_a - FREE_GCS_CLASS_A) / 1000.0 * PRICE_GCS_CLASS_A_PER_1K
    gcs_b_cost = max(0.0, proj_class_b - FREE_GCS_CLASS_B) / 1000.0 * PRICE_GCS_CLASS_B_PER_1K

    total_usd = vcpu_cost + gib_cost + gcs_storage_cost + gcs_a_cost + gcs_b_cost
    return {
        "projected_vcpu_sec": round(proj_vcpu_sec),
        "free_vcpu_sec": int(FREE_VCPU_SEC),
        "projected_gib_sec": round(proj_gib_sec),
        "free_gib_sec": int(FREE_GIB_SEC),
        "gcs_gb": round(gcs_bytes / (1024**3), 3),
        "free_gcs_gb": 5.0,
        "projected_class_a": round(proj_class_a),
        "free_class_a": int(FREE_GCS_CLASS_A),
        "projected_class_b": round(proj_class_b),
        "free_class_b": int(FREE_GCS_CLASS_B),
        "estimated_monthly_usd": round(total_usd, 2),
        "breakdown_usd": {
            "cloud_run": round(vcpu_cost + gib_cost, 2),
            "gcs_storage": round(gcs_storage_cost, 2),
            "gcs_ops": round(gcs_a_cost + gcs_b_cost, 2),
        },
    }


def format_digest(report: dict[str, Any]) -> str:
    """Format the weekly digest as a compact terminal report."""
    lines: list[str] = []
    meta = report["meta"]
    req = report["requests"]
    app = report["app"]
    client = report["client"]
    users = report["users"]
    gcs = report["gcs"]
    spend = report["spend"]

    lines.append(
        f"Parlay Club Weekly Digest ({meta['days']}d: {meta['start']} .. {meta['end']})"
    )
    lines.append(
        f"Project: {meta['project']}  Service: {meta['service']}  Bucket: {meta['bucket']}"
    )
    lines.append("")

    lines.append(
        f"Traffic: {req['total_requests']} reqs ({req['sse_requests']} SSE), "
        f"4xx={req['status_4xx']}, 5xx={req['status_5xx']}"
    )
    lines.append(
        f"Cold starts: {report['cold_starts']['cold_starts']} "
        f"(app boots={app['boot_count']}, max_mean={report['cold_starts']['max_mean_ms']} ms)"
    )
    lines.append(
        f"Slow SQLite: {app['slow_sqlite_total']}  "
        f"Paid API refreshes: {app['paid_api_calls_total']}  "
        f"Refresh errors: {app['refresh_errors_total']}"
    )

    if app["slow_sqlite_by_type"]:
        parts = [f"{k}={v}" for k, v in sorted(app["slow_sqlite_by_type"].items())]
        lines.append(f"  slow sqlite: {', '.join(parts)}")
    if app["paid_api_calls_by_type"]:
        parts = [f"{k}={v}" for k, v in sorted(app["paid_api_calls_by_type"].items())]
        lines.append(f"  paid calls:  {', '.join(parts)}")

    lines.append("")
    lines.append("Top slow routes (non-SSE):")
    if not req["top_slow_routes"]:
        lines.append("  (no route latency samples)")
    else:
        lines.append(
            f"  {'ROUTE':<30} {'N':>6} {'P50(ms)':>8} {'P95(ms)':>8} {'MAX(ms)':>8} {'MB':>7}"
        )
        for row in req["top_slow_routes"]:
            lines.append(
                f"  {row['route']:<30} {row['count']:>6} {row['p50_ms']:>8.1f} "
                f"{row['p95_ms']:>8.1f} {row['max_ms']:>8.1f} {row['resp_mb']:>7.3f}"
            )

    lines.append("")
    lines.append(
        f"Client taps: {client['total_samples']} total, "
        f"{client['rejected_samples']} rejected"
    )
    if not client["by_route"]:
        lines.append("  (no client timing samples)")
    else:
        lines.append(
            f"  {'KIND':<11} {'ROUTE':<30} {'BASIS':<11} {'N':>6} "
            f"{'P50(ms)':>8} {'P95(ms)':>8} {'MAX(ms)':>8}"
        )
        for row in client["by_route"]:
            lines.append(
                f"  {row['kind']:<11} {row['route']:<30} {row['basis']:<11} "
                f"{row['count']:>6} {row['p50_ms']:>8.1f} {row['p95_ms']:>8.1f} "
                f"{row['max_ms']:>8.1f}"
            )

    lines.append("")
    since = f" since {users['since']}" if users["since"] else ""
    lines.append(
        f"Signed-in users (Eastern calendar, weeks start Monday): "
        f"{users['distinct_users']} distinct{since}, "
        f"{users['rejected_entries']} rejected"
    )
    if not users["daily"]:
        lines.append("  (no signed-in activity)")
    else:
        for title, key, name in (
            ("Day", "daily", "date"),
            ("Week", "weekly", "week"),
            ("Month", "monthly", "month"),
        ):
            lines.append(f"  {title:<12} Users")
            for row in users[key]:
                note = "" if row["coverage"] == "complete" else f"  ({row['coverage']})"
                lines.append(f"  {row[name]:<12} {row['users']:>5}{note}")
    if users["truncated"]:
        lines.append(
            "  Warning: the log query hit its page limit; older entries are missing."
        )

    lines.append("")
    snap = gcs["objects"].get("latest_snapshot")
    snap_desc = (
        f"{snap['name']} ({snap['size'] / (1024 * 1024):.2f} MB)"
        if snap
        else "none"
    )
    lines.append(
        f"Litestream & GCS: metric_size={gcs['metric_total_mb']:.2f} MB, "
        f"objects={gcs['objects']['object_count']} ({gcs['objects']['total_mb']:.2f} MB), "
        f"latest_snapshot={snap_desc}"
    )

    lines.append("")
    lines.append(
        f"Estimated monthly spend: ${spend['estimated_monthly_usd']:.2f}/mo "
        f"(Run=${spend['breakdown_usd']['cloud_run']:.2f}, "
        f"GCS_store=${spend['breakdown_usd']['gcs_storage']:.2f}, "
        f"GCS_ops=${spend['breakdown_usd']['gcs_ops']:.2f})"
    )
    lines.append(
        f"  vCPU-s:  {spend['projected_vcpu_sec']:,} / {spend['free_vcpu_sec']:,} free"
    )
    lines.append(
        f"  GiB-s:   {spend['projected_gib_sec']:,} / {spend['free_gib_sec']:,} free"
    )
    lines.append(
        f"  Storage: {spend['gcs_gb']:.3f} / {spend['free_gcs_gb']:.1f} GB free"
    )
    lines.append(
        f"  Class A: {spend['projected_class_a']:,} / {spend['free_class_a']:,} free  |  "
        f"Class B: {spend['projected_class_b']:,} / {spend['free_class_b']:,} free"
    )
    return "\n".join(lines)


def build_report_from_data(
    *,
    project: str,
    service: str,
    bucket: str,
    days: int,
    start_iso: str,
    end_iso: str,
    vcpu: float,
    memory_gib: float,
    request_logs: list[dict[str, Any]],
    app_logs: list[dict[str, Any]],
    client_logs: list[dict[str, Any]],
    startup_series: list[dict[str, Any]],
    billable_series: list[dict[str, Any]],
    gcs_bytes_series: list[dict[str, Any]],
    gcs_ops_series: list[dict[str, Any]],
    gcs_objects: list[dict[str, Any]],
    engagement_logs: list[dict[str, Any]] | None = None,
    engagement_start_iso: str | None = None,
    engagement_truncated: bool = False,
) -> dict[str, Any]:
    """Assemble the full report dictionary from fetched or fixture data."""
    req_summary = analyze_request_logs(request_logs)
    app_summary = analyze_app_logs(app_logs)
    window_start = parse_eastern_timestamp(engagement_start_iso or start_iso)
    users_summary = analyze_signed_in_users(
        engagement_logs or [],
        window_start,
        parse_eastern_timestamp(end_iso),
        engagement_truncated,
    )
    # Client samples have their own query and page budget. Sharing the app-log
    # pool would let high tap counts crowd a full week of samples out of the cap.
    client_summary = analyze_client_timing(client_logs)
    cold_starts = analyze_startup_series(startup_series)
    billable_sec = sum_time_series_int_or_double(billable_series)
    gcs_bytes = latest_time_series_value(gcs_bytes_series)
    obj_summary = analyze_gcs_objects(gcs_objects)
    if gcs_bytes == 0.0 and obj_summary["total_mb"] > 0:
        gcs_bytes = obj_summary["total_mb"] * 1024 * 1024

    class_a_ops = 0.0
    class_b_ops = 0.0
    for ts in gcs_ops_series:
        method = str(ts.get("metric", {}).get("labels", {}).get("method", ""))
        val = sum_time_series_int_or_double([ts])
        if method in ("ListObjects", "WriteObject", "ComposeObject", "CopyObject"):
            class_a_ops += val
        else:
            class_b_ops += val

    spend = estimate_monthly_spend(
        days=days,
        billable_instance_sec=billable_sec,
        vcpu=vcpu,
        memory_gib=memory_gib,
        gcs_bytes=gcs_bytes,
        gcs_class_a_ops=class_a_ops,
        gcs_class_b_ops=class_b_ops,
    )

    return {
        "meta": {
            "project": project,
            "service": service,
            "bucket": bucket,
            "days": days,
            "start": start_iso,
            "end": end_iso,
        },
        "requests": req_summary,
        "app": app_summary,
        "client": client_summary,
        "users": users_summary,
        "cold_starts": cold_starts,
        "gcs": {
            "metric_total_mb": round(gcs_bytes / (1024 * 1024), 2),
            "class_a_ops_7d": round(class_a_ops),
            "class_b_ops_7d": round(class_b_ops),
            "objects": obj_summary,
        },
        "spend": spend,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Print a 7-day GCP performance, API usage, and spend digest."
    )
    parser.add_argument("--project", help="GCP project ID (default: env or gcloud)")
    parser.add_argument(
        "--service",
        default=os.environ.get("SERVICE", "parlay-club"),
        help="Cloud Run service name (default: parlay-club)",
    )
    parser.add_argument(
        "--bucket",
        default=os.environ.get("LITESTREAM_BUCKET", ""),
        help="Litestream GCS bucket (default: PROJECT-parlay-litestream-east1)",
    )
    parser.add_argument(
        "--days", type=int, default=7, help="Lookback window in days (default: 7)"
    )
    parser.add_argument(
        "--vcpu",
        type=float,
        default=1.0,
        help="Cloud Run container vCPU count (default: 1.0)",
    )
    parser.add_argument(
        "--memory-gib",
        type=float,
        default=1.0,
        help="Cloud Run container memory in GiB (default: 1.0)",
    )
    parser.add_argument(
        "--from-fixture",
        help="Read raw API responses from a local JSON fixture instead of calling GCP",
    )
    parser.add_argument("--json", action="store_true", help="Output JSON instead of text")
    args = parser.parse_args(argv)

    now = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)
    start = now - dt.timedelta(days=args.days)
    start_iso = start.isoformat().replace("+00:00", "Z")
    end_iso = now.isoformat().replace("+00:00", "Z")

    engagement_start = engagement_window_start(now, args.days)
    engagement_start_iso = engagement_start.isoformat().replace("+00:00", "Z")

    if args.from_fixture:
        with open(args.from_fixture, encoding="utf-8") as f:
            fx = json.load(f)
        report = build_report_from_data(
            project=fx.get("project", args.project or "fixture-project"),
            service=fx.get("service", args.service),
            bucket=fx.get("bucket", args.bucket or "fixture-bucket"),
            days=args.days,
            start_iso=fx.get("start", start_iso),
            end_iso=fx.get("end", end_iso),
            vcpu=args.vcpu,
            memory_gib=args.memory_gib,
            request_logs=fx.get("request_logs", []),
            app_logs=fx.get("app_logs", []),
            client_logs=fx.get("client_logs", []),
            startup_series=fx.get("startup_series", []),
            billable_series=fx.get("billable_series", []),
            gcs_bytes_series=fx.get("gcs_bytes_series", []),
            gcs_ops_series=fx.get("gcs_ops_series", []),
            gcs_objects=fx.get("gcs_objects", []),
            engagement_logs=fx.get("engagement_logs", []),
        )
    else:
        try:
            project = resolve_project(args.project)
            bucket = args.bucket or f"{project}-parlay-litestream-east1"
            token = resolve_access_token()

            req_filter = (
                f'logName="projects/{project}/logs/run.googleapis.com%2Frequests" '
                f'AND resource.type="cloud_run_revision" '
                f'AND resource.labels.service_name="{args.service}" '
                f'AND timestamp>="{start_iso}"'
            )
            app_filter = (
                f'resource.type="cloud_run_revision" '
                f'AND resource.labels.service_name="{args.service}" '
                f'AND jsonPayload.message:* '
                f'AND timestamp>="{start_iso}"'
            )
            client_filter = (
                f'resource.type="cloud_run_revision" '
                f'AND resource.labels.service_name="{args.service}" '
                f'AND jsonPayload.message="{CLIENT_TIMING_MESSAGE}" '
                f'AND timestamp>="{start_iso}"'
            )
            activity = " OR ".join(
                f'jsonPayload.message="{message}"'
                for message in ENGAGEMENT_ACTIVITY_MESSAGES
            )
            engagement_filter = (
                f'resource.type="cloud_run_revision" '
                f'AND resource.labels.service_name="{args.service}" '
                f"AND ({activity}) "
                f'AND timestamp>="{engagement_start_iso}"'
            )

            request_logs = fetch_log_entries(project, token, req_filter)
            app_logs = fetch_log_entries(project, token, app_filter)
            client_logs = fetch_log_entries(project, token, client_filter)
            engagement_truncated: list[bool] = []
            engagement_logs = fetch_log_entries(
                project,
                token,
                engagement_filter,
                max_pages=ENGAGEMENT_MAX_PAGES,
                truncated=engagement_truncated,
            )
            startup_series = fetch_time_series(
                project,
                token,
                f'metric.type="run.googleapis.com/container/startup_latencies" '
                f'AND resource.type="cloud_run_revision" '
                f'AND resource.label.service_name="{args.service}"',
                start_iso,
                end_iso,
                alignment_seconds=86400,
                aligner="ALIGN_DELTA",
            )
            billable_series = fetch_time_series(
                project,
                token,
                f'metric.type="run.googleapis.com/container/billable_instance_time" '
                f'AND resource.type="cloud_run_revision" '
                f'AND resource.label.service_name="{args.service}"',
                start_iso,
                end_iso,
                alignment_seconds=86400,
                aligner="ALIGN_SUM",
            )
            gcs_bytes_series = fetch_time_series(
                project,
                token,
                f'metric.type="storage.googleapis.com/storage/total_bytes" '
                f'AND resource.type="gcs_bucket" '
                f'AND resource.label.bucket_name="{bucket}"',
                start_iso,
                end_iso,
                alignment_seconds=3600,
                aligner="ALIGN_MEAN",
            )
            gcs_ops_series = fetch_time_series(
                project,
                token,
                f'metric.type="storage.googleapis.com/api/request_count" '
                f'AND resource.type="gcs_bucket" '
                f'AND resource.label.bucket_name="{bucket}"',
                start_iso,
                end_iso,
                alignment_seconds=86400,
                aligner="ALIGN_SUM",
            )
            gcs_objects = fetch_bucket_objects(bucket, token)

            report = build_report_from_data(
                project=project,
                service=args.service,
                bucket=bucket,
                days=args.days,
                start_iso=start_iso,
                end_iso=end_iso,
                vcpu=args.vcpu,
                memory_gib=args.memory_gib,
                request_logs=request_logs,
                app_logs=app_logs,
                client_logs=client_logs,
                startup_series=startup_series,
                billable_series=billable_series,
                gcs_bytes_series=gcs_bytes_series,
                gcs_ops_series=gcs_ops_series,
                gcs_objects=gcs_objects,
                engagement_logs=engagement_logs,
                engagement_start_iso=engagement_start_iso,
                engagement_truncated=bool(engagement_truncated),
            )
        except Exception as exc:  # noqa: BLE001
            print(f"weekly-stats: {exc}", file=sys.stderr)
            return 1

    if args.json:
        print(json.dumps(report, indent=2))
    else:
        print(format_digest(report))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
