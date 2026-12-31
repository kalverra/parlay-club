## Commit

fix(board): rank Good Price ahead of Fair in pools

Widened balanced and longshot shelves sorted only by score, so an unmeasured Fair Price leg at 90 could outrank an earned Good Price leg at 88 or 89 and fill the first slot. Sort by tag rank before score in the widened pools and the fit comparator, with a test pinning the Good Price lead in balanced, longshot, and fit paths.
