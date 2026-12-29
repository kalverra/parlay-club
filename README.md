<!-- rumdl-disable MD033 -->
<p align="center">
  <img src="web/static/icon-192.png" alt="Sunday Parlay Club football icon" width="96">
</p>

<h1 align="center">Sunday Parlay Club</h1>

<p align="center">
  <strong>Build NFL parlays with your friends. See what you're really betting on.</strong>
</p>

<!-- rumdl-enable MD033 -->

You and your friends were going to bet on Sunday anyway. Sunday Parlay Club gives you one place to build the parlay
together, a sharp friend to point out the dumb parts, and an honest record of how it all went.

It tracks bets. It never places them or touches your money.

## What it does

- 🏈 **Build together.** Share one Co-Op slip, go head-to-head in Versus, or play solo. Picks show up live for everyone.
- 🎯 **See the real chance.** Hit chances strip out the sportsbook's cut where the market allows, and show how fast they
  shrink with every leg.
- 🚩 **Get a heads-up.** Rip-off prices and picks that fight each other get called out. You can always ignore it.
- 📺 **Sweat it live.** Watch each leg's chance move as the games play out.
- 📒 **Keep score.** The Record Book remembers every win, bad beat, and brag, and tells bad luck from a bad bet.
- 💵 **Mind your money.** A private bankroll suggests small stakes and nudges you when you pass your own limits.

There's also weekly Pick-Em, for when you want the bragging rights without the bet.

## What we believe

1. **Fun, safety, and learning come first.** We never push you to bet more. A week with no bet is a good week.
2. **Vegas wins.** This app won't help you beat it. It will help you see what you're paying for the fun.
3. **Warn, never block.** We'll tell you it's a dumb bet. Then it's your call.
4. **Show it before you say it.** A simple picture beats a wall of numbers.
5. **Every term is one tap from plain English.**
6. **Think in odds, not certainties.** Good bets lose and bad bets win.
7. **Always show the chance.** As a percent, right beside the price.
8. **Parlays are the fun part and the expensive part.** On coin-flip legs at -110, the book keeps about 5% of a single
   bet and about 21% of a five-leg parlay.

The full version, with sources, is in [PHILOSOPHY.md](PHILOSOPHY.md). Every new feature has to hold up to it.

## Look closer

| To learn about | Read |
| --- | --- |
| Building and tracking parlays | [Slips](docs/concepts/slips.md) |
| Hit chances, price tags, and warnings | [Analyzer](docs/concepts/analyzer.md) |
| The math behind the numbers | [Odds math](docs/reference/odds-math.md) |
| Standings, stats, and history | [Record Book](docs/concepts/record-book.md) |
| Balances, stakes, and limits | [Bankroll](docs/concepts/bankroll.md) |
| Weekly winner picks | [Pick-Em](docs/concepts/pick-em.md) |
| How the system fits together | [Architecture](ARCHITECTURE.md) |
| What our words mean | [Glossary](GLOSSARY.md) |
| Running it and making changes | [Contributing](CONTRIBUTING.md) |

Under the hood, it's one Go server and a SQLite database, built to run on Google Cloud's free tier. Every number comes
from plain rules, with no AI in the loop.
