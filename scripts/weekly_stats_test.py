#!/usr/bin/env python3
"""Unit tests for scripts/weekly-stats.py using local fixture data."""

from __future__ import annotations

import importlib.util
import json
import os
import re
import tempfile
import unittest
from pathlib import Path
from typing import Any

SCRIPT_PATH = Path(__file__).resolve().parent / "weekly-stats.py"
GO_TIMING_PATH = (
    Path(__file__).resolve().parent.parent / "internal" / "web" / "client_timing.go"
)
SPEC = importlib.util.spec_from_file_location("weekly_stats", SCRIPT_PATH)
assert SPEC is not None and SPEC.loader is not None
weekly_stats = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(weekly_stats)


class WeeklyStatsTests(unittest.TestCase):
    def test_normalize_route_and_latency(self) -> None:
        self.assertEqual(
            weekly_stats.normalize_route("https://parlay.hamricklabs.io/slips/42/panel?x=1"),
            "/slips/{id}/panel",
        )
        self.assertEqual(
            weekly_stats.normalize_route("/games/401873051"),
            "/games/{id}",
        )
        self.assertAlmostEqual(weekly_stats.parse_latency_ms("0.250s") or 0.0, 250.0)
        self.assertIsNone(weekly_stats.parse_latency_ms("invalid"))

    def test_build_report_from_fixture(self) -> None:
        fixture = {
            "project": "parlay-club",
            "service": "parlay-club",
            "bucket": "parlay-club-parlay-litestream",
            "start": "2026-12-01T00:00:00Z",
            "end": "2026-12-08T00:00:00Z",
            "request_logs": [
                {
                    "httpRequest": {
                        "requestUrl": "https://example.com/slips/12/panel",
                        "status": 200,
                        "latency": "0.100s",
                        "responseSize": "1048576",
                    }
                },
                {
                    "httpRequest": {
                        "requestUrl": "https://example.com/slips/15/panel",
                        "status": 500,
                        "latency": "0.300s",
                        "responseSize": "1048576",
                    }
                },
                {
                    "httpRequest": {
                        "requestUrl": "https://example.com/slips/15/events",
                        "status": 200,
                        "latency": "900.0s",
                        "responseSize": "2048",
                    }
                },
                {
                    "httpRequest": {
                        "requestUrl": "https://example.com/nope",
                        "status": 404,
                        "latency": "0.010s",
                        "responseSize": "512",
                    }
                },
            ],
            "app_logs": [
                {"jsonPayload": {"message": "listening"}},
                {"jsonPayload": {"message": "slow sqlite odds for week"}},
                {"jsonPayload": {"message": "slow sqlite tx"}},
                {"jsonPayload": {"message": "refresh sync odds"}},
                {"jsonPayload": {"message": "refresh sync odds props"}},
                {"jsonPayload": {"message": "refresh failed"}},
                # A valid-looking sample in the app-log pool must not be counted:
                # client samples come from their own query and budget.
                {
                    "jsonPayload": {
                        "message": "client timing",
                        "kind": "htmx",
                        "route": "/",
                        "basis": "swap-paint",
                        "duration_ms": 42.0,
                    }
                },
            ],
            "client_logs": [
                {
                    "jsonPayload": {
                        "message": "client timing",
                        "kind": "htmx",
                        "route": "/slips/{id}/pick/results",
                        "basis": "swap-paint",
                        "duration_ms": 180.5,
                        "request_ms": 150.0,
                    }
                },
            ],
            "startup_series": [
                {"points": [{"value": {"distributionValue": {"count": "2", "mean": 3200.5}}}]}
            ],
            "billable_series": [
                {"points": [{"value": {"int64Value": "50000"}}]}
            ],
            "gcs_bytes_series": [
                {
                    "points": [
                        {
                            "interval": {"endTime": "2026-12-08T00:00:00Z"},
                            "value": {"doubleValue": str(120 * 1024 * 1024)},
                        }
                    ]
                }
            ],
            "gcs_ops_series": [
                {
                    "metric": {"labels": {"method": "WriteObject"}},
                    "points": [{"value": {"int64Value": "2000"}}],
                },
                {
                    "metric": {"labels": {"method": "GetObject"}},
                    "points": [{"value": {"int64Value": "1000"}}],
                },
            ],
            "gcs_objects": [
                {
                    "name": "parlay.db/generations/abc/0001.ltx",
                    "size": str(85 * 1024 * 1024),
                    "updated": "2026-12-08T00:00:00Z",
                }
            ],
        }

        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
            json.dump(fixture, f)
            fixture_path = f.name

        try:
            report = weekly_stats.build_report_from_data(
                project=fixture["project"],
                service=fixture["service"],
                bucket=fixture["bucket"],
                days=7,
                start_iso=fixture["start"],
                end_iso=fixture["end"],
                vcpu=1.0,
                memory_gib=1.0,
                request_logs=fixture["request_logs"],
                app_logs=fixture["app_logs"],
                client_logs=fixture["client_logs"],
                startup_series=fixture["startup_series"],
                billable_series=fixture["billable_series"],
                gcs_bytes_series=fixture["gcs_bytes_series"],
                gcs_ops_series=fixture["gcs_ops_series"],
                gcs_objects=fixture["gcs_objects"],
            )
            self.assertEqual(report["requests"]["total_requests"], 4)
            self.assertEqual(report["requests"]["sse_requests"], 1)
            self.assertEqual(report["requests"]["status_4xx"], 1)
            self.assertEqual(report["requests"]["status_5xx"], 1)
            self.assertEqual(report["requests"]["top_slow_routes"][0]["route"], "/slips/{id}/panel")
            self.assertEqual(report["app"]["slow_sqlite_total"], 2)
            self.assertEqual(report["app"]["paid_api_calls_total"], 2)
            self.assertEqual(report["app"]["refresh_errors_total"], 1)
            self.assertEqual(report["client"]["total_samples"], 1)
            self.assertEqual(report["client"]["rejected_samples"], 0)
            self.assertEqual(
                report["client"]["by_route"][0]["route"],
                "/slips/{id}/pick/results",
            )
            self.assertEqual(report["cold_starts"]["cold_starts"], 2)
            self.assertEqual(report["spend"]["projected_vcpu_sec"], round(50000 * (30.0 / 7.0)))
            self.assertEqual(report["spend"]["projected_gib_sec"], round(50000 * (30.0 / 7.0)))
            self.assertGreater(report["spend"]["estimated_monthly_usd"], 0.0)

            digest = weekly_stats.format_digest(report)
            self.assertIn("Parlay Club Weekly Digest", digest)
            self.assertIn("/slips/{id}/panel", digest)
            self.assertIn("Client taps: 1 total, 0 rejected", digest)
            self.assertIn("/slips/{id}/pick/results", digest)
            self.assertIn("Estimated monthly spend:", digest)

            import contextlib
            import io

            buf = io.StringIO()
            with contextlib.redirect_stdout(buf):
                rc = weekly_stats.main(["--from-fixture", fixture_path, "--json"])
            self.assertEqual(rc, 0)
            cli_report = json.loads(buf.getvalue())
            self.assertEqual(cli_report["spend"]["projected_vcpu_sec"], round(50000 * (30.0 / 7.0)))
            self.assertEqual(cli_report["spend"]["projected_gib_sec"], round(50000 * (30.0 / 7.0)))
        finally:
            os.unlink(fixture_path)


    def test_client_timing_rejects_malformed_and_unrelated_samples(self) -> None:
        self.assertIsNone(weekly_stats.parse_client_timing_ms(True))
        self.assertIsNone(weekly_stats.parse_client_timing_ms(float("nan")))
        self.assertIsNone(weekly_stats.parse_client_timing_ms(-1))
        self.assertIsNone(weekly_stats.parse_client_timing_ms("120"))
        self.assertEqual(weekly_stats.parse_client_timing_ms(12), 12.0)

        entries = [
            # Three HTMX taps on one route, so the percentiles are readable.
            self._client_entry("htmx", "/slips/{id}/pick/results", "swap-paint", 100.0),
            self._client_entry("htmx", "/slips/{id}/pick/results", "swap-paint", 200.0),
            self._client_entry("htmx", "/slips/{id}/pick/results", "swap-paint", 300.0),
            # A full-page tap that has a paint entry, and one that fell back to DCL.
            {
                "jsonPayload": {
                    "message": "client timing",
                    "kind": "navigation",
                    "route": "/groups/{id}/week",
                    "basis": "fcp",
                    "duration_ms": 900.0,
                    "fcp_ms": 850.0,
                    "load_ms": 1200.0,
                }
            },
            self._client_entry("navigation", "/groups/{id}/week", "dcl", 700.0),
            # Refused samples: wrong basis for the kind, missing duration, a string
            # duration, a negative duration, an unknown route, and an unknown kind.
            self._client_entry("htmx", "/", "fcp", 10.0),
            {"jsonPayload": {"message": "client timing", "kind": "htmx", "route": "/", "basis": "swap-paint"}},
            self._client_entry("htmx", "/", "swap-paint", "fast"),
            self._client_entry("htmx", "/", "swap-paint", -5.0),
            self._client_entry("htmx", "/slips/123/panel", "swap-paint", 10.0),
            self._client_entry("tap", "/", "swap-paint", 10.0),
            # Unrelated logs carry no client sample and must not be counted anywhere.
            {"jsonPayload": {"message": "http request", "route": "/client-timing", "duration_ms": 6.0}},
            {"jsonPayload": {"message": "slow sqlite tx", "duration_ms": 6.0}},
        ]

        summary = weekly_stats.analyze_client_timing(entries)
        self.assertEqual(summary["total_samples"], 5)
        self.assertEqual(summary["rejected_samples"], 6)

        rows = {
            (row["kind"], row["route"], row["basis"]): row
            for row in summary["by_route"]
        }
        self.assertEqual(
            set(rows),
            {
                ("htmx", "/slips/{id}/pick/results", "swap-paint"),
                ("navigation", "/groups/{id}/week", "fcp"),
                ("navigation", "/groups/{id}/week", "dcl"),
            },
        )
        htmx = rows[("htmx", "/slips/{id}/pick/results", "swap-paint")]
        self.assertEqual(htmx["count"], 3)
        self.assertAlmostEqual(htmx["p50_ms"], 200.0)
        self.assertAlmostEqual(htmx["p95_ms"], 290.0)
        self.assertAlmostEqual(htmx["max_ms"], 300.0)

    def test_client_timing_route_allowlist_matches_go(self) -> None:
        source = GO_TIMING_PATH.read_text(encoding="utf-8")
        block = source.split("var clientTimingRoutes = map[string]bool{", 1)[1]
        block = block.split("\n}", 1)[0]
        go_routes = set(re.findall(r'"([^"]+)"\s*:\s*true', block))
        self.assertEqual(go_routes, set(weekly_stats.CLIENT_TIMING_ROUTES))

    def test_client_timing_bases_match_go(self) -> None:
        source = GO_TIMING_PATH.read_text(encoding="utf-8")
        block = source.split("var clientTimingBases = map[string]map[string]bool{", 1)[
            1
        ]
        block = block.split("\n}", 1)[0]
        go_bases = {
            kind: set(re.findall(r'"([^"]+)"\s*:\s*true', inner))
            for kind, inner in re.findall(r'"([^"]+)":\s*\{([^}]*)\}', block)
        }
        self.assertEqual(
            go_bases,
            {kind: set(bases) for kind, bases in weekly_stats.CLIENT_TIMING_BASES.items()},
        )

    @staticmethod
    def _client_entry(
        kind: str, route: str, basis: str, duration: Any
    ) -> dict[str, Any]:
        return {
            "jsonPayload": {
                "message": "client timing",
                "kind": kind,
                "route": route,
                "basis": basis,
                "duration_ms": duration,
            }
        }


if __name__ == "__main__":
    unittest.main()
