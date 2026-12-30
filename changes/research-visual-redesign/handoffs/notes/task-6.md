### Done

- Replaced the team context card in `web/templates/research_bet.html` with an above-the-fold hero (`data-team-hero`) holding the four-row head-to-head EPA matchup chart (`data-epa-matchup-chart`, `data-epa-matchup-row`) and the Recent form L5 scoring-margin plus game-total bar charts (`data-team-form-chart`, `data-default-mode`, `data-team-form-panel="margin"` / `"total"`) with target line, summaries, and cached ATS/O-U pills.
- Dropped the duplicate matchup strip and the 1-tile Market box from the team section.
- Kept the existing overall EPA rank spectrum inside a collapsed `Overall EPA ranks` disclosure (`data-epa-overall`), and moved venue, weather, kickoff, and key injuries into a compact `Conditions & key injuries` card (`data-team-conditions`) below the hero.
- Updated `TestResearchBetGameMarketRendersTeamContext` with prior-week settled games and cached historical lines, asserting the new chart hooks, summaries, ATS/O-U labels, collapsed overall ranks, and hero-before-conditions order.

### Deviations

- None.

### Open issues

- The recent-form chart currently renders both the Margin and Total panels visible; Phase 4's `Margin | Total` toggle can hide the non-default panel using `data-default-mode` and `data-team-form-panel`.
- The team bar marks are static `div`s with `title` tooltips until Phase 4 turns them into inspectable buttons with bar-detail popovers.

### Next-phase notes

- New template hooks on `/build/bet` team pages: `data-team-context`, `data-team-hero`, `data-epa-matchup-chart`, `data-epa-matchup-row`, `data-team-form-chart`, `data-default-mode`, `data-team-form-panel`, `data-team-form-opp-ats`, `data-epa-overall`, `data-team-conditions`, `data-team-conditions-strip`, and `data-epa-tier` on EPA bars.
- The overall EPA rank spectrum (`data-epa-spectrum`, `data-epa-rank`) still renders inside the collapsed `data-epa-overall` disclosure, so a Phase 4 `Matchup | Overall` switch can reuse it without data changes.
- Both the preview partial and the full team page now share the four matchup row keys (`away_off_pass_vs_home_def_pass`, `away_off_rush_vs_home_def_rush`, `home_off_pass_vs_away_def_pass`, `home_off_rush_vs_away_def_rush`).
- `good-vibes verify generate` refreshed `web/static/app.css` for the new template classes.

### Commit

feat(research): streamline team research layout

Team research repeated the matchup and buried the EPA and recent-form charts under summary tiles. The team page now leads with head-to-head EPA matchup bars and L5 margin/total charts, with conditions and injuries kept compact below.
