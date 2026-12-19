## Commit

fix(progress): handle expanded prop play impacts

Expanding db.IsPlayerMarket routed the 14 new prop markets into live play impact matching without updating PASS_INT, SACKS, FG_MADE, XP_MADE, RUSH_TDS, or REC_TDS handling, which flipped polarity on interceptions and sacks and dropped field goals. This updates play matching, text scoping, and impact polarity, adds regression tests, and updates the remaining route, analyzer, and export docs to include Defense and the expanded baselines.
