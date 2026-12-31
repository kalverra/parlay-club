## Done

- Passed the slip's games into `eval.ReadPairs`, using each game's home and away teams both in `slipFavDogTeams` and in the game map for `analyzer.Lint`, so cross-team spread-plus-moneyline pairs resolve the same favorite/dog archetype as the estimator.
- Added mixed spread and moneyline legs to the agreement fixture, covering both directions of the missing-side inference.
- Pluralized the details label to `All 1 pair` when there is one read, and updated its tests.

## Commit

fix(eval): name missing pair side from game teams

A slip with a spread on one team and a moneyline on the other could not name the inferred side, so a measured pair showed "Not enough past games like this to say." The reader now uses the slip's games for the same favorite/dog naming the estimator uses, and the single-pair details label reads grammatically.
