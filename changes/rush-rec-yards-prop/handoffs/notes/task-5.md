# Task 5: Wire `RUSH_REC_YDS` through `modelv2` and `analyzer`

## Done

- `modelv2` exports `MarketRushRecYds` and gives the market copula proxies: RB1/RB2 fall back to `RB1_RUSH_YDS` then
  `RB1_REC_YDS`, WR/TE use their own receiving node (then `RB1_RUSH_YDS`), and QB uses `GAME_TOTAL`. The artifact still
  has no dedicated GBDT tree, so `EngineV2` keeps its market-anchor and overlay fallback.
- `analyzer` treats `RUSH_REC_YDS` as a player prop, yardage market, and rush over. That turns on the median trap,
  shrinking role, teammate-out bump, favorable/tough matchup rush split, trailing-RB warning, clock-drain stack, v1
  sharp-line thresholds and diff text, and v2 RB role/script fit.
- Same-player inverse combo warnings now cover `RUSH_REC_YDS` against `RUSH_YDS`, `RUSH_ATT`, `REC_YDS`, and
  `RECEPTIONS`.
- `signals.go` sums `RushYds + RecYds` for research ranks and L5 opponent profiles.
- `docs.go` rule thresholds and `docs/reference/analyzer-rules.md` / `docs/reference/odds-math.md` list the market and
  its live-progress variance.
- Unit tests cover copula proxy selection and correlation, the missing GBDT fallback, inverse combo warnings, trailing
  RB, median trap, v1 sharp-line threshold, and research rank/materialized stat sums.

## Deviations

- The design named an `isRushMarket` helper in `internal/analyzer`; no such function exists. Rush membership lives in
  `rushOver`, `MatchupDefenseRank`, `resolveLegRole`, and the v2 script-fit switch, so those were all updated instead.

## Open issues

None.

## Next-phase notes

- `RUSH_REC_YDS` is deliberately mapped to the rush split for `MatchupDefenseRank`. A combined market also depends on
  passing defense, but the analyzer has no position-aware split here; revisit if research cards look misleading for
  receiving backs.
- The board and web surfaces from this phase still need the market. `docs/concepts/slips.md` still lists only the eight
  original player markets.
- Copula correlation for a same-player `RUSH_REC_YDS` plus `RUSH_YDS` pair is positive (0.5 with the current loading),
  so it correctly raises joint probability rather than tripping a conflict.

## Commit

Wire rush plus rec yards through the analyzer and copula

The market needs analyzer rules and model proxies before it can grade or correlate on a slip, and the copula should reuse
the existing rushing/receiving nodes until a retrain adds a dedicated tree.
