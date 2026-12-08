## Commit

fix(eval): fix eval metrics and record headings

Averaging American odds, mixing unbettable opposite-side combos into pair discovery and red-conflict backtests, and ignoring one-way anytime TD baseline holds distorted offline eval results, while `text-ink` on the Record Book transparency subheadings broke contrast on dark themes. These fixes align eval odds averaging and hold resolution with the live analyzer and record book, exclude `book_refuses` pairs from discovery and red-conflict backtests, separate same-player from same-team archetypes, and let the transparency subheadings inherit the page foreground color.
