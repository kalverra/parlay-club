"""End-to-end walk-forward pipeline, stability perturbation, and export tests."""

from __future__ import annotations

import gzip
import json
import math
from pathlib import Path

import numpy as np
import polars as pl
from sklearn.tree import DecisionTreeRegressor

from export import export_pipeline_outputs, validate_artifact_bundle_dict
import train
from train import (
    _assert_pipeline_gates,
    _sklearn_tree_to_flat,
    load_real_lines_jsonl,
    run_walk_forward_training,
)


def test_walk_forward_pipeline_and_export(
    synthetic_nfl_data: tuple[pl.DataFrame, pl.DataFrame],
    tmp_path: Path,
) -> None:
    player_df, team_df = synthetic_nfl_data
    result = run_walk_forward_training(
        player_df,
        team_df,
        seasons=[2021, 2022, 2023, 2024],
        n_trials=2,
        min_held_out_seasons=3,
        seed=42,
        enforce_gates=True,
    )

    assert result.held_out_seasons == [2022, 2023, 2024]
    val = result.validation
    assert val["sufficient_markets"] == []
    assert val["sgp_status"] == "insufficient"
    assert val["outcome_fit_nll"] <= val["naive_ewma_nll"] + 1e-4
    assert result.stability_mae <= 0.05

    for market, dm in result.prop_models.items():
        assert dm.real_line_status == "insufficient"
        assert dm.calibrator.method == "platt"
        assert dm.calibrator.platt_a == 1.0
        assert dm.calibrator.platt_b == 0.0
        assert dm.provenance is not None
        assert dm.provenance["data_source"] == "none"

    artifact_out = tmp_path / "v2.json.gz"
    parity_out = tmp_path / "parity_vectors.json"
    report_out = tmp_path / "latest.md"

    bundle = export_pipeline_outputs(
        result,
        artifact_path=artifact_out,
        parity_path=parity_out,
        report_path=report_out,
        version="v2.0.0-test",
    )
    validate_artifact_bundle_dict(bundle)

    exported = json.loads(gzip.decompress(artifact_out.read_bytes()))
    assert exported["version"] == "v2.0.0-test"
    assert exported["feature_schema_version"] == bundle["feature_schema_version"]
    assert "cal_weeks" not in exported

    parity = json.loads(parity_out.read_text(encoding="utf-8"))
    assert len(parity["leg_vectors"]) >= 100
    assert len(parity["copula_vectors"]) >= 5
    report_txt = report_out.read_text(encoding="utf-8")
    assert "Provenance" in report_txt
    assert "insufficient" in report_txt


def test_real_lines_pipeline_and_sufficient_market(
    synthetic_nfl_data: tuple[pl.DataFrame, pl.DataFrame],
    tmp_path: Path,
) -> None:
    player_df, team_df = synthetic_nfl_data
    qb_rows = (
        player_df.filter((pl.col("season") == 2024) & (pl.col("position") == "QB"))
        .sort(["season", "week", "player_id"])
        .to_dicts()
    )
    wr_rows = (
        player_df.filter((pl.col("season") == 2024) & (pl.col("position") == "WR"))
        .sort(["season", "week", "player_id"])
        .to_dicts()
    )

    espn_map: dict[str, str] = {}
    lines_path = tmp_path / "real_lines.jsonl"
    jsonl_records: list[str] = []

    # Generate >= 250 validation rows for PASS_YDS across books/lines in 2024 weeks 1..10
    books = ["DraftKings", "FanDuel", "BetMGM", "Caesars", "ESPNBet", "BetRivers", "Fanatics", "HardRock", "BallyBet", "Circa", "Pinnacle", "BetOnline"]
    line_specs = [
        (-95.0, 0.94),
        (-75.0, 0.86),
        (-50.0, 0.76),
        (-30.0, 0.66),
        (-10.0, 0.56),
        (10.0, 0.44),
        (30.0, 0.34),
        (50.0, 0.24),
        (75.0, 0.14),
        (95.0, 0.06),
    ]
    for row in qb_rows:
        gsis = str(row["player_id"])
        espn = f"ESPN_{gsis}"
        espn_map[espn] = gsis
        actual = float(row["pass_yds"])
        base_line = 235.5
        for b_idx, book in enumerate(books[:4]):
            for offset, base_p in line_specs:
                line = max(100.5, base_line + offset)
                if actual == line:
                    continue
                hit = actual > line
                p_fair = base_p
                jsonl_records.append(
                    json.dumps(
                        {
                            "season": int(row["season"]),
                            "week": int(row["week"]),
                            "week_type": "REG",
                            "game_id": str(row["game_id"]),
                            "market": "PASS_YDS",
                            "espn_id": espn,
                            "side": "OVER",
                            "line": line,
                            "book": book if b_idx % 2 == 0 else "FanDuel",
                            "fair_ref": {"prob": p_fair, "source": "two_way", "label": "no-vig"},
                            "result": "hit" if hit else "miss",
                            "push": False,
                        }
                    )
                )

    # Add a small number of REC_YDS rows (< 250) so REC_YDS remains insufficient
    for row in wr_rows[:10]:
        gsis = str(row["player_id"])
        espn = f"ESPN_{gsis}"
        espn_map[espn] = gsis
        actual = float(row["rec_yds"])
        line = 45.5
        hit = actual > line
        jsonl_records.append(
            json.dumps(
                {
                    "season": int(row["season"]),
                    "week": int(row["week"]),
                    "week_type": "REG",
                    "game_id": str(row["game_id"]),
                    "market": "REC_YDS",
                    "espn_id": espn,
                    "side": "OVER",
                    "line": line,
                    "book": "DraftKings",
                    "fair_ref": {"prob": 0.52, "source": "two_way", "label": "no-vig"},
                    "result": "hit" if hit else "miss",
                    "push": False,
                }
            )
        )

    # Also add a push row to verify pushes are dropped
    jsonl_records.append(
        json.dumps(
            {
                "season": 2024,
                "week": 1,
                "week_type": "REG",
                "game_id": str(qb_rows[0]["game_id"]),
                "market": "PASS_YDS",
                "espn_id": f"ESPN_{qb_rows[0]['player_id']}",
                "side": "OVER",
                "line": 200.0,
                "book": "DraftKings",
                "fair_ref": {"prob": 0.50, "source": "two_way", "label": "no-vig"},
                "result": "push",
                "push": True,
            }
        )
    )

    lines_path.write_text("\n".join(jsonl_records) + "\n", encoding="utf-8")
    real_lines_df = load_real_lines_jsonl(lines_path)
    assert "push" not in set(real_lines_df["result"].unique())

    result = run_walk_forward_training(
        player_df,
        team_df,
        seasons=[2021, 2022, 2023, 2024],
        n_trials=2,
        min_held_out_seasons=3,
        seed=42,
        enforce_gates=True,
        real_lines_df=real_lines_df,
        espn_map=espn_map,
    )

    assert "PASS_YDS" in result.validation["sufficient_markets"]
    assert "REC_YDS" not in result.validation["sufficient_markets"]

    pass_model = result.prop_models["PASS_YDS"]
    assert pass_model.real_line_status == "sufficient"
    assert 0.0 <= pass_model.market_blend_weight <= 1.0
    assert pass_model.provenance is not None
    assert pass_model.provenance["data_source"] == "archive"
    assert pass_model.provenance["samples"] >= 250
    cal_weeks = pass_model.provenance["cal_weeks"]
    val_weeks = pass_model.provenance["weeks"]
    assert cal_weeks and val_weeks
    assert max(int(w.split("-")[-1]) for w in cal_weeks) < min(int(w.split("-")[-1]) for w in val_weeks)

    rec_model = result.prop_models["REC_YDS"]
    assert rec_model.real_line_status == "insufficient"
    assert rec_model.calibrator.method == "platt"
    assert rec_model.calibrator.platt_a == 1.0
    assert rec_model.calibrator.platt_b == 0.0

    # Gate check restricts model-vs-market to sufficient markets
    _assert_pipeline_gates(result.validation, result.market_validation)


def test_no_synthetic_p_market_path_exists() -> None:
    """Assert _baseline_market_grid and synthetic p_market generation are deleted from ml/train.py."""
    assert not hasattr(train, "_baseline_market_grid")
    src = Path(train.__file__).read_text(encoding="utf-8")
    assert "_baseline_market_grid" not in src
    assert '["p_market"]' not in src


def test_sklearn_missing_only_split_produces_finite_threshold() -> None:
    """When sklearn splits purely on NaN vs constant non-NaN, exported threshold must be finite."""
    x = np.array([[1.0], [1.0], [1.0], [np.nan], [np.nan], [np.nan]], dtype=np.float64)
    y = np.array([0.0, 0.0, 0.0, 1.0, 1.0, 1.0], dtype=np.float64)
    dt = DecisionTreeRegressor(max_depth=2, min_samples_leaf=1, random_state=42)
    dt.fit(x, y)

    leaf_ids = dt.apply(x)
    leaf_values = {int(lid): float(np.mean(y[leaf_ids == lid])) for lid in np.unique(leaf_ids)}
    flat = _sklearn_tree_to_flat(dt, np.array([0], dtype=np.int64), leaf_values)

    for node in flat.nodes:
        assert math.isfinite(node["threshold"])
        assert math.isfinite(node["leaf"])
    assert math.isclose(flat.eval_scalar([1.0]), 0.0, abs_tol=1e-12)
    assert math.isclose(flat.eval_scalar([float("nan")]), 1.0, abs_tol=1e-12)
    json.dumps(flat.to_dict(), allow_nan=False)
