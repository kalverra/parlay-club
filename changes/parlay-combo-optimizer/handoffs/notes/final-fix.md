## Commit

fix(board): align optimizer scoring and player matching

The optimizer DFS previously used raw player IDs and an approximate parlay
score that drifted from gradeParlay, risking misranked candidates and player
cap mismatches. Sharing analyzer.ScoreParlay, matching players via db.SamePlayer,
deduplicating lint counting, and fixing the Red-conflict test and slips docs
resolve all review findings.
