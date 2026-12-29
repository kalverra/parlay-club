## Commit

fix(bankroll): suppress graded loss-limit heads-up

A graded slip's loss limit was treating its settled wager as unsettled and warning on winning bets, so graded loss-limit edits now stay silent while spend limits are unchanged. Restored the tray and wager doc facts, documented the sizing defaults and bounds, and declared the architecture and glossary amendments.
