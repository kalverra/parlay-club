## Commit

fix(navigation): stop Back loops, split bets

Back could bounce between an inner screen and its server parent because the parent recorded the child as its previous screen, and every bet shared one trail key. Removing the current entry before a back click, keying `/research/bet` by path plus query, sharing one Record Book href builder, and fixing the stale docs and sandbox link close those gaps.
