# Task 6: Wire `RUSH_REC_YDS` through `board`, `web`, and the leg form

## Done

- `board` maps `RUSH_REC_YDS` to the Rushing chip, gives it a 120-yard prominence scale, treats it as a rush market for
  fits-slip badges and matchup ranks, and allows an Over as a B-grade stack partner.
- `web/games.go` ranks the combined market between rushing attempts and receiving yards on a player's prop pills, and
  `web/protection.go` makes an Over protection-eligible as an RB leg.
- `web/research.go` sums nflverse rushing plus receiving yards into a `RUSH_REC_YDS` fallback series, lists it among RB
  primary markets and the standard research/option order.
- `web/templates/partials.html` offers the market in the manual leg form select.
- Unit tests pin the board category, prominence scale, stack-partner rule, protection tier, and pill rank; handler tests
  cover the standalone game-props partial, RB research market tab/chart, the leg form option, and manual leg creation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `isReceivingMarket` in `board/signals.go` deliberately still excludes `RUSH_REC_YDS`. The receiving branch would pair a
  combined-yards prop on the underdog team with a favorite spread, which is the wrong game script.
- `analyzer.MatchupDefenseRank` still routes `RUSH_REC_YDS` through the rush split, so smash-matchup and matchup-sort
  badges only hear about rush defense. Task 5 flagged the same gap for receiving backs.
- The research chart renders whatever `RUSH_REC_YDS` series is present; ESPN game logs supply it, so the nflverse sum is
  only a fallback when the stored game log lacks the market.
- Task 7 still owns `docs/concepts/slips.md`; the board UI now shows the market under Rushing, so that doc's category
  wording should match.

## Commit

Add rush-reception yards to the board and web

The market was already ingested, graded, and analyzed, but the board and research surfaces still hid it. Mapping it to
Rushing and the RB paths keeps it pickable and researchable without adding a ninth category chip.
