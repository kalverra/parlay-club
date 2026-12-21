## Commit

fix(research): tighten game and defense-rank seams

Pass a nil analyzed-games map to relatedBetCards when report.HasGame is false so board.Explore does not grade related rows against a zero-value analyzer.Game. Populate OppOverallDef and OppPosDef on research.PlayerReport using newDefRank and reuse mapDefRankBadge in internal/web, removing the duplicated defense-rank tier helper.
