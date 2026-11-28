---
id: data-sources
title: Data sources
type: reference
summary: ESPN scoreboard, rosters, game logs, and injuries, Open-Meteo weather, Parlay API and The Odds API lines, props, and credits, nfelo, nflverse, player matching, and the API archive.
tags: [data, espn, scoreboard, games, sync, fixtures, weather, open-meteo, venues, odds, parlay-api, the-odds-api, props, lines, bookmakers, links, credits, budget, enrichment, fallback, nfelo, nflverse, projections, spreads, quarterbacks, archive, raw-responses, sqlite, rosters, gamelogs, injuries, player-matching]
---

# Data sources

## Summary

Each source gets a client package under `internal/ingest/`. A client takes a base URL and an `*http.Client` in its
constructor, defaults to a 10 second timeout, sends `User-Agent: parlay-club`, returns plain structs, and never touches
the database. The caller decides when to fetch and writes results through the `Store`.

## Response archive

Every successful call to ESPN, Open-Meteo, Parlay API, and The Odds API is saved raw before the client parses it. The
ingest `*http.Client` built in `cmd/server` has `archive.Transport` as its transport, so those clients stay
database-free and cannot forget a call. Bulk season dataset clients (`nfelo` and `nflverse`) are excluded: `cmd/server`
wires them with a separate plain `*http.Client` (`newBulkClient`) without `archive.Transport`, because they upsert
directly into their parsed tables.

- A 2xx response of at most 8 MiB is kept. The uncompressed bytes go in `api_bodies`, gzipped and keyed by their
  SHA-256, so an unchanged payload stores one body row. Each call adds one `api_responses` row with the source, key,
  method, redacted URL, status, time, duration, and body hash.
- Non-2xx responses, transport errors, timeouts, and bodies over the cap pass through unrecorded. A sink error is logged
  and dropped, so the client still gets its response.
- The stored URL keeps every query parameter except the odds APIs' `apiKey`, which becomes `REDACTED`. Odds responses
  also fill `credits_remaining` from `x-requests-remaining` and `credits_used` from `x-requests-last`.
- The `key` is the `sync_state` key that `refresh` puts in the request context. If a client forgets the label, the
  transport falls back to `host + path`. Parlay API calls use `odds:lines`; The Odds API calls use `odds:theoddsapi`.
  Both hosts map to `source = "odds"`.

The archive is research data. No page or route reads it. See [Response archive](../concepts/archive.md) for the tables,
the read API, and the size check.

## ESPN (free, no auth, unofficial)

### Scoreboard

`GET https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard`

With no params it returns the current week. For a specific week: `?seasontype={2|3}&week={n}&dates={season}`.

| Field                                                            | Use                                                                      |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `season.year`, `season.type`, `week.number`                      | Week row                                                                 |
| `events[].id`                                                    | `games.id`                                                               |
| `events[].date`                                                  | `kickoff_utc`                                                            |
| `events[].competitions[0].competitors[].homeAway`                | Which side the competitor is (`home` or `away`)                          |
| `events[].competitions[0].competitors[].team.abbreviation`        | `home_team` or `away_team`                                               |
| `events[].competitions[0].competitors[].team.displayName`        | `home_name` or `away_name`                                               |
| `events[].competitions[0].competitors[].team.id`                 | `home_espn_id` or `away_espn_id`                                         |
| `events[].competitions[0].competitors[].team.logo`               | `home_logo` or `away_logo` (`https://` URLs only; empty when missing)    |
| `events[].competitions[0].competitors[].score`                   | `home_score` or `away_score`, only for a live or final game              |
| `events[].competitions[0].venue`                                 | `venue_id`, `venue_name`, `is_indoor` from `id`, `fullName`, `indoor`    |
| `events[].status.type.state`                                     | `pre` → `SCHEDULED`, `in` → `LIVE`, `post` → `FINAL`                     |
| `events[].status.period`                                         | `period` (live quarter/overtime period, `NULL` unless `LIVE`)            |
| `events[].status.displayClock`, `status.type.name`, `shortDetail`| `clock` (live clock or break label like `"Halftime"`, `NULL` unless `LIVE`) |

- Keep all events returned on the scoreboard regardless of day of week (Thursday, Black Friday, Saturday, Sunday,
  Monday, Christmas Wednesday, etc.).
- A scheduled game has no score, even when ESPN sends a placeholder zero. `Period` and `Clock` are populated only for
  `LIVE` games (`nil` for `SCHEDULED` and `FINAL`).
- An unknown event state is an error, not a guess.
- Upsert the week and each game; never delete them, so a flexed game keeps its ID. Rerunning a sync with the same
  response leaves every row, including `updated_at`, unchanged.

### Summary (injuries and live box score)

`GET https://site.api.espn.com/apis/site/v2/sports/football/nfl/summary?event={id}`

- `Summary(ctx, eventID)` returns a `GameSummary` containing both `InjuriesJSON` (raw `injuries` JSON array or `"[]"`
  when absent) and `BoxScore` from a single `/summary` request. `SummaryInjuries(ctx, eventID)` and
  `BoxScore(ctx, eventID)` remain available for callers that only need one slice.
- `ParseInjuries(rawJSON)` parses per-team injury lists filtered to key positions (`QB`, `RB`, `WR`, `TE`, `LT`, `C`,
  `CB`, `S`, plus `OT`). Non-key positions are omitted.
- Each team group includes `LogoURL` (from `team.logo`). Injuries include `AthleteID`, `FullName`, `Position`, `Status`,
  `HeadshotURL` (from `athlete.headshot.href`), and a formatted `Detail` string.
- For `LIVE` games, `refresh` persists the marshaled `BoxScore` into `games.boxscore_json` alongside
  `games.injuries_json`.

### Roster

`GET https://site.api.espn.com/apis/site/v2/sports/football/nfl/teams/{espnTeamID}/roster`

- `Roster(ctx, espnTeamID)` flattens position groups into
  `[]RosterPlayer{ID, FullName, Position, HeadshotURL, InjuryStatus, InjuryDate}` (with `HeadshotURL` from
  `headshot.href`), skipping entries without an athlete ID or full name.
- Each athlete's `injuries` array (`status`, `date`) is decoded and reduced to the highest-priority non-empty status
  (`Out` > `Doubtful` > `Questionable` > `Injured Reserve` > first non-empty) and its `date`. When `injuries` is empty
  or has no non-empty status, both fields are `""`, which clears any prior injury status in `roster_players` on sync.
- All ESPN logo and headshot URLs are trimmed and accepted only when they use `https://` with a non-empty host
  (returning `""` otherwise).

### Game log

`GET https://site.web.api.espn.com/apis/common/v3/sports/football/nfl/athletes/{athleteID}/gamelog`

- `GameLog(ctx, athleteID)` fetches game log data through `webBaseURL` (defaulting to
  `https://site.web.api.espn.com/apis/common/v3/sports/football/nfl`).
- The parser matches header names dynamically (`names` and category-scoped `labels`, never positional indices).
- Walks regular-season and postseason event rows for the current season, most recent first.
- Counts `GamesPlayed`, populates `Markets map[string][]float64` for `PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_ATT`,
  `REC_YDS`, `RECEPTIONS`, `ANYTIME_TD` (rushing + receiving + return TDs), `RUSH_REC_YDS` (rushing + receiving yards,
  emitted whenever either yard column exists with a missing column counted as zero), and `KICKER_PTS` (`FG made * 3 + XP
  made`), and decodes the top-level `events` map into `Entries []GameLogEntry` (`EventID`, `Week`, `Opponent`, `AtVs`,
  `Result`, `Score`) aligned 1:1 with `Markets` and persisted in `player_gamelogs.games_json`.

## Open-Meteo (free, no auth)

```text
GET https://api.open-meteo.com/v1/forecast?latitude={lat}&longitude={lon}
    &hourly=temperature_2m,precipitation,wind_speed_10m,wind_gusts_10m
    &wind_speed_unit=mph&temperature_unit=fahrenheit&precipitation_unit=inch
    &timezone=UTC&start_hour={kickoff hour}&end_hour={kickoff hour + 2h}
```

- The kickoff window is the hour containing kickoff and the two after it, three hourly values. `start_hour` is kickoff
  in UTC rounded down to the hour, and `end_hour` is two hours later.
- `temp_f` is the temperature at the kickoff hour. `wind_mph` and `wind_gust_mph` are the window's maximum sustained
  wind and maximum gust. `precip_in` is the window's maximum hourly precipitation.
- Every hour in the window must be present and set. A missing hour, a null value, or a window the source does not cover
  is an error, not a zero.
- `Client.Forecast(ctx, venue, kickoff)` returns the four values above as a `weather.Forecast`.

### Venue coordinates

`internal/ingest/weather/venues.go` maps an ESPN venue ID to its name, latitude, and longitude. Coordinates are for the
stadium itself, not the city center. The map covers every venue on the 2026 regular-season scoreboards, weeks 1 through
18, including the international games, because the scoreboard response carries no coordinates.

`VenueByID` returns the venue and `true`. An unknown ID returns `false` and an empty venue, so the caller can log it and
leave that game's weather NULL. Add a venue when a new stadium appears.

## Parlay API (free tier: 1,000 credits/month)

Base: `https://parlay-api.com/v1/sports/americanfootball_nfl`. It is an Odds API-compatible feed. Every call carries the
key as the `apiKey` query param and sends `User-Agent: parlay-club`. `odds.NewClient(baseURL, apiKey, httpClient)`
defaults an empty base URL to the root above and a nil client to a 10 second timeout. An empty key is an error before
any request goes out.

### Credits

Every response, the free event list included, carries `x-requests-remaining`, `x-requests-used`, and `x-requests-last`.
The client returns them as `Credits{Remaining, Used, Last}`. A missing or unreadable remaining count is an error,
because the caller cannot enforce a credit floor without it. The used and last counts are informational and default to
zero.

### Game lines

`GET /odds?regions=us&markets=h2h,spreads,totals&oddsFormat=american&includeLinks=true&includeSids=true` costs 3 credits
and returns every book's three game markets. `Client.Lines(ctx)` maps them into one `Line` per book and selection,
shaped like an `odds` row:

| `Line` field | Source                                                           |
| ------------ | ---------------------------------------------------------------- |
| `EventID`    | `events[].id`                                                    |
| `Book`       | `bookmakers[].key`                                               |
| `MarketType` | `h2h` → `ML`, `spreads` → `SPREAD`, `totals` → `TOTAL`            |
| `Team`       | The outcome's name for a moneyline or spread; empty for a total  |
| `Side`       | `TEAM` for a moneyline or spread; `OVER` or `UNDER` for a total  |
| `Line`       | NULL for a moneyline; the point for a spread or total            |
| `Price`      | `price`, American                                                |
| `Link`       | The outcome's `link`, the book's deep link; empty when absent    |
| `Sid`        | The outcome's `sid`, the book's selection ID; empty when absent  |
| `EventSid`   | `bookmakers[].sid`, the book's own event ID; empty when absent   |

- The two deep-link flags cost no extra credits. A 2026-11-07 probe of The Odds API measured `x-requests-last` at 3 with
  and without them for the three game markets, and at 1 with and without them for one prop market. The outcome fields
  land on each outcome, not on the market or book; `event_sid` comes from the bookmaker block. A book may omit either,
  so a missing link is normal and the row stores NULL.
- On Parlay API, only FanDuel outcomes currently carry a validated `link` and `sid`, and only while a matching native
  quote is open; those FanDuel `marketId` values can carry non-US jurisdiction prefixes (such as `734.*` or `717.*`).
  DraftKings and other books omit them. Lock-time The Odds API enrichment fills DraftKings links, any missing FanDuel
  link, and preferred `42.*` FanDuel links for missing markets on locked slips; see
  [Enrichment and fallback](#enrichment-and-fallback). A later Parlay-only refresh with `NULL` links preserves stored
  links on unchanged lines via `Store.UpsertOdds`. A week whose enrichment has paused keeps the primary rows, and an
  unlinked leg renders as a manual `no link` entry in export.
- A market key the client does not read produces no rows, so the same client can serve prop requests.
- A book that omits a market produces no rows for it. Some books omit the moneyline on future games.
- A `regions=us` response includes exchanges and DFS books that may quote only one side of a two-way market. An outcome
  with a null or missing `price`, or a spread or total with no `point`, is skipped rather than failing the whole sync. A
  moneyline outcome whose name is neither team, such as a three-way feed's `Draw`, is skipped too.
- `Team` stays the provider's display name; the caller maps it to an ESPN abbreviation.

### Event list and matching

`GET /events` is free and returns `id`, `home_team`, `away_team`, and `commence_time`. Parlay API can send
`commence_time: null` on a fixture whose kickoff is not yet reported; `Client.Events` skips that event instead of
failing the list. It parses a valid `commence_time` as RFC 3339 and stores it in UTC.

`MatchEvents` pairs each event with one game when `home_team` and `away_team` equal the game's ESPN `displayName`s and
`commence_time` is within 12 hours of `kickoff_utc`, in either direction. The result maps game ID to event ID. Each
event and each game is used at most once, so input order decides a rare tie. Unmatched events come back in input order
for logging.

### Bookmakers

`Book` keeps the API's bookmaker key. The saved 2026-11-07 `us` response carried `draftkings`, `fanduel`, `betmgm`,
`betrivers`, `betus`, `betonlineag`, `bovada`, `lowvig`, and `mybookieag`. Parlay API's `regions=us` also includes
exchanges and DFS books such as `prizepicks`, `pick6`, `kalshi`, and `polymarket`; their unpriced or one-sided quotes
are skipped. Keep only keys a live response returns. A member's home book with no row for a selection falls back to the
median in [odds math](odds-math.md).

### Bulk props

```text
GET /props?eventId={id}
    &markets=team_totals,player_pass_yds,player_pass_tds,player_rush_yds,player_rush_attempts,
        player_reception_yds,player_receptions,player_anytime_td,player_kicking_points,
        player_rush_reception_yds
    &oddsFormat=american&includeLinks=true&includeSids=true&limit=10000
```

`/props` costs a flat 3 credits per call, whatever the number of markets or bookmakers returned. The default page is 500
rows; `limit=10000` fits a whole game's board in one call. Unlike `/odds`, the response is a flat JSON array of quote
objects, one row per book, player, market, and period:

| Field                                                    | Use                                                            |
| -------------------------------------------------------- | -------------------------------------------------------------- |
| `event_id`                                               | Event ID; a row for another event is skipped                   |
| `bookmaker`                                              | `Prop.Book`                                                    |
| `player`, `player_name`                                  | The subject, with `player_name` as a legacy alias              |
| `market_key`                                             | Canonical or alias key, mapped to a market type (table below)  |
| `period`                                                 | Keep empty or `FULL`; skip `1H`, `Q1`, and `UNKNOWN`           |
| `odds_type`, `projection_type`                           | Keep empty or `standard` (case-insensitive); skip `goblin`, `demon`, `alt`, etc. |
| `line`                                                   | `Prop.Line`; NULL for an anytime touchdown                     |
| `over_price`, `under_price`                              | `Prop.Price` for the `OVER` and `UNDER` rows                   |
| `over_link`, `under_link`                                | `Prop.Link` for each side; empty when absent                   |
| `over_sid`, `under_sid`                                  | `Prop.Sid` for each side; empty when absent                    |

`Client.Props(ctx, eventID)` filters to standard/primary lines and returns at most one `OVER` and one `UNDER` `Prop` per
book, market, and normalized subject (or one `YES` row with a NULL line for `ANYTIME_TD`, even when the wire sends
`0.5`). `team_totals` sets `Team` to the full team name; every other market sets `PlayerName`. A row with no line, no
price, or no subject or book is skipped, so unpriced DFS rows never reach `refresh`.

- **Standard-line filtering:** When `odds_type` or `projection_type` is non-empty, only `"standard"` (case-insensitive)
  is accepted; tagged alternates (`"goblin"`, `"demon"`, `"alt"`, etc.) are dropped so they cannot overwrite standard
  lines.
- **Primary-line selection:** For markets with a line (everything except `ANYTIME_TD`), `parseProps` groups each book's
  remaining quotes by `(book, market_type, normalizePropSubject(subject))`, merging separate over/under items at the
  same line, and keeps the single most balanced primary line:
  1. Two-sided quotes beat one-sided quotes.
  2. Among two-sided quotes, minimize `|impliedProb(over) - impliedProb(under)|`, breaking ties toward `-110`
     (`|over + 110| + |under + 110|`), then smallest `|over - under|`.
  3. Among one-sided quotes, pick the price closest to `-110`.

| Parlay API key                   | Aliases                                                          | Market       |
| -------------------------------- | ---------------------------------------------------------------- | ------------ |
| `team_totals`                    |                                                                  | `TEAM_TOTAL` |
| `player_pass_yds`                | `player_passing_yards`, `player_pass_yards`                      | `PASS_YDS`   |
| `player_pass_tds`                | `player_passing_tds`, `player_passing_touchdowns`                | `PASS_TDS`   |
| `player_rush_yds`                | `player_rushing_yards`, `player_rush_yards`                      | `RUSH_YDS`   |
| `player_rush_attempts`           | `player_rushing_attempts`                                        | `RUSH_ATT`   |
| `player_rush_reception_yds`      | `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, `player_rush_rec_yds` | `RUSH_REC_YDS` |
| `player_reception_yds`           | `player_receiving_yds`, `player_receiving_yards`                  | `REC_YDS`    |
| `player_receptions`              |                                                                  | `RECEPTIONS` |
| `player_anytime_td`              | `player_anytime_touchdown_scorer`, `anytime_td`, `anytime_touchdown_scorer` | `ANYTIME_TD` |
| `player_kicking_points`          |                                                                  | `KICKER_PTS` |

FanDuel sends `player_rush_reception_yds` for the combined rushing-and-receiving market while DraftKings sends
`player_rushing_+_receiving_yards`; the alias map collapses both onto `RUSH_REC_YDS` so the dual-book board can pair
their quotes.

Parlay API rows carry validated prop links and sids on FanDuel only today. `odds:props:{game}` warms Parlay-only during
`RunPrefill` (triggered automatically on the first authenticated full-page visit at or after 6:00 AM ET on a scheduled
game day while upcoming non-`FINAL` games remain on that date via `prefill:gameday` in `sync_state`, scoped to that
date's upcoming games—or all upcoming week games when invoked manually via the optional `POST /internal/prefill`
fallback on a non-game day—with 15-minute idempotency) and runs on demand when someone opens an upcoming game on an
`OPEN` slip's pick board, taps "Load them" or "Refresh odds", or opens a research view. Browsing (`RunPrefill`,
`SyncGameProps`, `SyncPickGame`, `ForcePickRefresh`, and research views) stays Parlay-only whenever Parlay API succeeds
with props; `KickSlipExportEnrich` runs lock-only, market-scoped enrichment via `odds:props:enrich:{game}:{market}` without
re-calling Parlay API. `odds:props:{game}` is stale after 30 minutes on the game's Eastern date or within 6 hours of
kickoff, and 2 hours otherwise (subject to a 2-minute cooldown on manual refresh), and is skipped once kickoff has
passed. Before matching players, it syncs rosters for both teams (`espn:roster:{team}`). It checks the Parlay API
150-credit floor (`OddsPropsFloor`), calls `Client.Props`, maps `TEAM_TOTAL` to the game's team abbreviation, and
canonicalizes player names and teams via batch resolution against `player_matches` and `roster_players`.

## The Odds API (free tier: 500 credits/month)

Base: `https://api.the-odds-api.com/v4/sports/americanfootball_nfl`. It speaks the same Odds API wire format as Parlay
API. `odds.NewClient(odds.TheOddsAPIBaseURL, cfg.TheOddsAPIKey, httpClient)` builds it, and `refresh` wires it as
`FallbackLines`. An empty `THE_ODDS_API_KEY` disables the provider.

### Credits and sync state

Every response carries the same `x-requests-remaining`, `x-requests-used`, and `x-requests-last` headers. Refresh stores
the remaining balance in `sync_state` under `odds:theoddsapi` (`refresh.TheOddsAPISource`). The `odds:` prefix makes the
archive record these responses as `source = "odds"` and fill their credit columns. The primary balance stays under
`odds:lines`.

### Game lines

```text
GET /odds?regions=us&markets=h2h,spreads,totals&oddsFormat=american&includeLinks=true&includeSids=true
GET /odds?bookmakers=draftkings,fanduel&markets={missing markets}&oddsFormat=american&includeLinks=true&includeSids=true
```

The full fallback call (`Client.Lines`) costs 3 credits (all three markets across `regions=us`). Lock-time enrichment
uses `Client.LinesForMarkets(ctx, markets, bookmakers)` with `bookmakers=draftkings,fanduel` and only the deduplicated
missing game-line markets from `odds.APIMarketKey`, costing 1 credit per requested market. DraftKings and FanDuel
outcomes carry `link` and `sid`, and each bookmaker block carries its own event `sid`, so a DraftKings combined export
link has both IDs it needs.

### Enrichment and fallback

Refresh keeps browsing, pre-fill, and pick-time syncs Parlay-only whenever Parlay API succeeds. The Odds API runs only
on lock-time enrichment or as fallback:

- **Enrichment (lock-only, market-scoped).** When `KickSlipExportEnrich` runs on a locked slip, it inspects upcoming
  legs for missing DraftKings links or non-`42` FanDuel `marketId` prefixes (`odds.PreferredFanDuelMarketPrefix = "42"`),
  runs one free `/events` check to verify `refresh.TheOddsAPIEnrichFloor` (40 credits) and match all affected games, and
  calls `LinesForMarkets` (for missing game-line markets) and/or per-game `EventPropsForMarkets` (for missing prop
  markets) scoped to `draftkings,fanduel`. A primary row with no link—or a FanDuel row with a non-`42` `marketId` prefix
  when The Odds API carries a `42.*` link—adopts The Odds API's `link`, `sid`, and `event_sid`. If the linked line
  differs, the row also adopts The Odds API's line and price, so the stored line matches the deep link. A primary row
  that already has a valid `42.*` link keeps its line, price, and link; a missing sid backfills only when the lines
  match, and a missing event sid always backfills. Selections only The Odds API quotes are appended, filling missing
  books and markets. `Store.UpsertOdds` preserves stored `link`, `sid`, and `event_sid` when a later Parlay-only refresh
  upserts `NULL` on an unchanged line, and clears stale `link`/`sid` (while preserving `event_sid`) if the line moves.
- **Fallback.** When Parlay API is unconfigured, errors, sits below its floor, or returns zero rows, The Odds API serves
  the whole week (`Lines`, 3 credits) or game (`EventProps`, 10 credits) if it has at least 25 credits
  (`refresh.TheOddsAPIFallbackFloor`). Its event IDs fill `games.odds_event_id` only for games that have no stored ID,
  so a transient primary failure does not churn an existing ID.
- **Failures.** `odds.ErrNoAPIKey` means the provider is disabled, not failed. If one provider fails while the other
  succeeds, refresh logs a warning and commits the surviving rows, so the source does not back off. If every configured
  provider fails, the sync returns the joined error and refresh backs off for 5 minutes with cached rows still served.

### Per-event props

```text
GET /events/{id}/odds?regions=us&markets={prop markets}
    &oddsFormat=american&includeLinks=true&includeSids=true
GET /events/{id}/odds?bookmakers=draftkings,fanduel&markets={missing prop markets}
    &oddsFormat=american&includeLinks=true&includeSids=true
```

The call costs 1 credit per market returned, unlike Parlay API's flat 3-credit `/props`. `Client.EventProps` fetches all
10 prop markets across `regions=us` (10 credits) for fallback, while `Client.EventPropsForMarkets(ctx, eventID, markets,
bookmakers)` fetches only the requested prop markets and `bookmakers=draftkings,fanduel` for lock-time enrichment (1
credit per missing market). Both map `bookmakers[].markets[].outcomes[]` into `Prop` rows and copy `bookmakers[].sid`
into `Prop.EventSid`.

In `odds:props:{game}` and `odds:props:enrich:{game}:{market}`, `odds.MergeProps` merges a Parlay API board with a per-event
board from The Odds API, deduplicating any primary collisions on
`(book, market_type, team, normalizePropSubject(player_name), side)` (matching punctuation and generational-suffix
variants such as `"D.J. Moore"` / `"DJ Moore"` and `"Kenneth Walker III"` / `"Kenneth Walker"`, preferring linked rows,
then prices closest to `-110`):

- **Enrichment (lock-only, market-scoped).** When `KickSlipExportEnrich` finds upcoming prop legs on a locked slip
  missing DraftKings links or `42.*` FanDuel links and The Odds API has at least 40 credits (`TheOddsAPIEnrichFloor`),
  refresh calls `EventPropsForMarkets` per affected game for only those missing markets and `draftkings,fanduel`, merges
  against existing current prop rows at a unified `FetchedAt`, and records
  `odds:props:enrich:{game}:{market}` in one transaction without bumping `odds:props:{game}`. Unlinked primary rows (and FanDuel rows carrying a non-`42` `marketId`
  prefix when The Odds API carries `42.*`) gain `link`, `sid`, and `event_sid` (and adopt the linked line and price if
  they differ).
- **Fallback.** When Parlay API is unconfigured, errors, returns no props, or sits below 150 credits, The Odds API
  serves the game's props via `EventProps` if it has at least 25 credits (`TheOddsAPIFallbackFloor`).

## nfelo (free, no auth)

Base: `https://raw.githubusercontent.com/greerreNFL/nfelo/main/output_data`. The data comes from a public GitHub repo
and needs no key or account. `nfelo.NewClient(baseURL, httpClient)` defaults an empty base URL to the root above and a
nil client to a 10 second timeout. `Client.Projections(ctx)` fetches the one file the app uses:

```text
GET /historic_projected_spreads.csv
```

It holds about 1,550 rows from 2021 through the current week. The client reads every column by header name, never by
position, and ignores the nameless pandas index in the first column. A missing required header is an error, a row with
an empty required cell is dropped, and a non-numeric number is an error.

| Field                          | Column                                          | Use                                                                |
| ------------------------------ | ----------------------------------------------- | ------------------------------------------------------------------ |
| `Season`, `Week`               | `season`, `week`                                | Match to a `weeks` row                                             |
| `Home`, `Away`                 | `home_team`, `away_team`                        | Match to `games.home_team` and `games.away_team`, then map to ESPN |
| `HomeSpread`                   | `home_line_pre_regression`                      | Model spread from the home side; negative favors the home team     |
| `HomeWinProb`                  | `home_probability_nfelo`                        | Home win probability, 0 to 1                                       |
| `HomeQB`, `AwayQB`             | `home_538_qb`, `away_538_qb`                    | The starting quarterback the model used                            |
| `HomeQBAdj`, `AwayQBAdj`       | `home_538_qb_adj`, `away_538_qb_adj`            | Quarterback adjustment in Elo points                               |

- The spread is from the home side: a negative number means the home team is favored. `home_line_close` is the market
  line, and `home_closing_line_rounded_nfelo` echoes it on most current rows, so neither is the model number.
  `home_line_pre_regression` is the pure pre-regression rating.
- Team codes that differ from ESPN's are mapped: `OAK` → `LV` and `WAS` → `WSH`. Every other code already matches. An
  unmapped code passes through unchanged, so the game gets no row and refresh logs the unmatched CSV row at debug.
- The file has no played flag. A played game keeps its last pre-game projection.

Refresh writes the current regular-season week's matching rows into `nfelo_games`; see
[Data refresh](../concepts/data-refresh.md). Bulk `nfelo` responses are not archived in `api_responses` or
`api_bodies`; refresh upserts them directly into the parsed table. The real file saved on 2026-11-09 is
`internal/ingest/nfelo/testdata/historic_projected_spreads.csv`.

## nflverse (free, no auth)

Base: `https://github.com/nflverse/nflverse-data/releases/download` (`DefaultBaseURL`), with `FFOpportunity` reading
from `https://github.com/ffverse/ffopportunity/releases/download/latest-data` (`DefaultFFOpportunityBaseURL`) when
using `DefaultBaseURL`. The data comes from public GitHub releases and needs no key or account.
`nflverse.NewClient(baseURL, httpClient)` defaults an empty base URL to `DefaultBaseURL` and a nil client to a 30
second timeout, sends `User-Agent: parlay-club`, and parses every CSV by header name. A missing required column or
non-numeric cell is an error; optional columns (`passing_cpoe` on player stats, `season_type` on `ep_weekly`) are read
when present.

| Method | Path | Key columns / behavior |
| --- | --- | --- |
| `Players(ctx)` | `GET /players/players.csv` | Maps `gsis_id`, `pfr_id`, and `espn_id` (plus `display_name`, `latest_team`, `position`); skips rows missing `gsis_id` or `espn_id`. |
| `TeamStats(ctx, season)` | `GET /stats_team/stats_team_week_{season}.csv` | Reads `season`, `week`, `season_type`, `team`, `opponent_team`, `passing_epa`, `rushing_epa`, `attempts`, `carries`, `passing_yards`, `rushing_yards`, and joins each game's opponent row onto `OppPassingEPA`, `OppRushingEPA`, `OppAttempts`, `OppCarries`, `OppPassingYards`, and `OppRushingYards`. |
| `PlayerStats(ctx, season)` | `GET /stats_player/stats_player_week_{season}.csv` | Reads `player_id` (GSIS ID), `player_display_name` (falling back to `player_name`), `position` (`FB`/`HB` normalized to `RB`), `team`, `opponent_team` (mapped via `mapTeam`), `season`, `week`, `season_type`, `target_share`, `air_yards_share`, `wopr`, `passing_epa`, optional `passing_cpoe`, `rushing_epa`, `receiving_epa`, `targets`, `carries`, `attempts`, `receptions`, yard/TD counts (`passing_*`, `rushing_*`, `receiving_*`), `fg_made`, and `pat_made` (stored as `kicker_pts = 3*fg_made + pat_made`); skips rows missing identity cells and defaults blank/`NA` optional stat cells to `0`. |
| `SnapCounts(ctx, season)` | `GET /snap_counts/snap_counts_{season}.csv` | Reads `pfr_player_id`, `player`, `team`, `season`, `game_type` (`REG`, `POST`, `WC`, `DIV`, `CON`, `SB`, `PRE`), `week`, `offense_snaps`, and `offense_pct`. |
| `FFOpportunity(ctx, season)` | `GET https://github.com/ffverse/ffopportunity/releases/download/latest-data/ep_weekly_{season}.csv` (or `/ff_opportunity/ep_weekly_{season}.csv` on custom base URLs) | Reads `season`, `posteam` (mapped via `mapTeam`), `week` (deriving `SeasonTypeRegular` vs `SeasonTypePostseason` when optional `season_type` is absent), `player_id` (GSIS ID), `full_name`, `position` (`FB`/`HB` normalized to `RB`), and expected volume/TD columns (`pass_yards_gained_exp`, `rush_yards_gained_exp`, `rec_yards_gained_exp`, `receptions_exp`, `pass_touchdown_exp`, `rush_touchdown_exp`, `rec_touchdown_exp`); defaults blank/`NA` numeric cells to `0`, and refresh treats failures as fail-soft. |

- Season types normalize to ESPN integers: `PRE` → `1`, `REG` → `2`, and `POST`/`WC`/`DIV`/`CON`/`SB` → `3`. When
  `ep_weekly_{season}.csv` omits `season_type`, weeks `> 18` (`> 17` for seasons `<= 2020`) map to `3` and earlier weeks
  map to `2`.
- Team abbreviations that differ from ESPN normalize via `mapTeam`: `JAC` → `JAX`, `LA` → `LAR`, `OAK` → `LV`, `SD` →
  `LAC`, `STL` → `LAR`, and `WAS` → `WSH`.
- Refresh writes regular and postseason rows for the active season into `nflverse_player_ids`, `nflverse_team_weeks`,
  and `nflverse_player_weeks` under `nflverse:season:{year}`, deriving `carry_share` (`carries / team_carries`),
  copying `passing_cpoe` to `cpoe`, and merging `FFOpportunity` expected yards, receptions, and touchdowns onto
  `espn_id` (or logging a warning and continuing without expected opportunity on error); see
  [Data refresh](../concepts/data-refresh.md). Bulk `nflverse` responses are not archived in `api_responses` or
  `api_bodies`. Real 2026 fixtures saved on 2026-11-15 (and `ep_weekly_2026.csv` saved on
  2026-11-25) live in `internal/ingest/nflverse/testdata/`.

## Player matching

Sportsbooks format player names differently from ESPN and from each other (for example, `"Ollie Gordon II"`,
`"Ollie Gordon"`, and `"Ollie Gordon II (MIA)"`). Parlay API also omits the player's team on prop quotes. Player
matching strips tags, normalizes names, and canonicalizes each prop to an ESPN athlete ID, canonical `FullName`, and
team:

- **Tag stripping (`StripPlayerTag`):** removes a trailing parenthetical tag such as `" (MIA)"` or `" (LAR)"` from the
  sportsbook player name. When the inner token is 2–4 uppercase ASCII letters, it is also returned as `teamHint`.
- **Normalization (`NormalizePlayerName`):** strips any trailing parenthetical tag via `StripPlayerTag`, folds common
  Latin accents (`á`→`a`, `é`→`e`, `ñ`→`n`, etc.), lowercases, strips `.`, `'`, `-`, and `,`, collapses spaces, and
  drops a trailing generational suffix (`jr`, `sr`, `ii`, `iii`, `iv`, `v`) when preceded by a space.
- **Unified batch resolution (`db.BatchPlayerResolver`):** `internal/db/canonical_players.go` is the single
  player-matching engine shared by prop ingest (`mapPropsToOdds`), game research (`loadGameResearch`), and single-row
  leg resolution (`Store.ResolvePlayerMatch`). Each caller preloads `roster_players` (`RosterForTeams`) and
  `player_matches` (`PlayerMatchesForTeams`) once per game:
  1. Strips any `(TEAM)` tag via `StripPlayerTag` and validates `teamHint` against the game's home and away teams.
  2. Checks cached `player_matches` for the normalized name (`manual = 1` wins first, using `teamHint` to disambiguate
     when valid, and refusing ambiguous non-manual hits).
  3. On a cache miss, checks cached `roster_players` (disambiguating by `teamHint` when valid) and queues newly
     discovered `player_matches(odds_name, team, espn_athlete_id, manual=0)` rows for batch upsert via
     `UpsertPlayerMatches` (preserving existing `manual = 1` overrides). `ResolvedPlayer` carries `AthleteID`,
     `FullName`, `Team`, `Position`, and `HeadshotURL` from the matched `RosterPlayer`.
  4. On prop ingest (`mapPropsToOdds`), rewrites `odds.player_name` to the canonical `roster_players.full_name`, sets
     `odds.team` to the matched team, preserves a valid `teamHint` on a miss, collapses unmatched casing variants within
     the same game batch by normalized name, and deduplicates same-book collisions on
     `(game_id, book, market_type, team, player_name, side)` (preferring linked rows and then rows with more
     `link`/`sid`/`event_sid` fields).
- **Board and grading alignment:** `board.matchPlayer` (`internal/board/board.go`) extracts `teamHint` via
  `db.StripPlayerTag` when `team` is empty. `grader.GradeLeg` (`internal/grader/grader.go`) uses `db.IsPlayerMarket`,
  `db.StripPlayerTag`, and `db.NormalizePlayerName` so box-score grading handles `(TEAM)` tags, accents, and suffixes
  identically to ingest and research.
- **Manual overrides (`SaveManualPlayerMatch`):** writes `manual = 1` in `player_matches`. Auto-matching never
  overwrites a manual match. A manual save clears conflicting auto-matches for the opponent in that matchup, and
  backfills `team` on matching `odds` rows and `team` and `player_id` on matching `legs` rows.

## Budget

Two free tiers fund the odds data. Refresh checks each balance after that provider's free event list and before its paid
call. Both balances live in `sync_state`: `odds:lines` for Parlay API and `odds:theoddsapi` for The Odds API.

### Parlay API

The free tier is 1,000 credits a month. Target at most 800, leaving room for testing and playoff weeks.

- `odds:lines` runs on the per-game-day morning pre-fill (first authenticated full-page visit at or after 6:00 AM ET on
  a scheduled game day while upcoming non-`FINAL` games remain on that date via `prefill:gameday` in `sync_state`, or
  optional `POST /internal/prefill` fallback; 15 min idempotency), on-demand pick-time views
  (`SyncPickLines`/`SyncPickGame`: 15 min when today has upcoming non-`FINAL` games in ET or within 2 h of an upcoming
  kickoff, 2 h otherwise; 2 min cooldown in `ForcePickRefresh`), and in sandbox `RunOnce` (45 min with 2+ upcoming
  non-`FINAL` games today in ET, 3 h with 1 upcoming game today, 12 h when tomorrow ET has games, 24 h otherwise).
  Page-load `Kick()` omits `odds:lines` outside that one-shot per-game-day pre-fill, and all runs skip the fetch once
  every game of the week has kicked off.
- `odds:props:{game}` warms Parlay-only during `RunPrefill` for today's upcoming non-`FINAL` games in ET (or all
  upcoming week games on a non-game-day manual fallback; 15 min idempotency) and runs on demand on `OPEN`-slip pick-time
  views, "Load them", "Refresh odds" (2 min cooldown), or research views (stale after 30 min on the game's Eastern date
  or within 6 h of kickoff, 2 h otherwise), and only while at least 150 credits remain (`refresh.OddsPropsFloor`). Each
  game is one flat 3-credit `/props` call for all ten markets, not one credit per market.
- `odds:lines` runs only while at least 50 credits remain (`refresh.OddsLinesFloor`).
- Below a floor, serve cached rows and show "lines paused until the monthly reset".
- The rough split: lines are about 20 calls × 3 = 60 credits a week, and props about 6 games × 3 = 18 a week, or about
  72 a month. That is about 312 credits a month at the high end. Props stop first, at 150, which protects lines.

### The Odds API

The free tier is 500 credits a month. Browsing, pre-fill, and pick-time syncs spend **0** The Odds API credits when
Parlay API is healthy.

- Enrichment runs **only on slip lock** (`KickSlipExportEnrich`) while at least 40 credits remain
  (`refresh.TheOddsAPIEnrichFloor`), using one free `/events` check and market-scoped `LinesForMarkets` /
  `EventPropsForMarkets` (`draftkings,fanduel` only) for missing links—costing 1 credit per missing market instead of 3
  for all game lines or 10 per game for all props. Below 40 credits, the free `/events` call still refreshes the balance,
  but no paid enrichment runs, leaving 15 credits of headroom above the 25-credit fallback reserve.
- Fallback runs in `odds:lines` (`Lines`, 3 credits) and `odds:props:{game}` (`EventProps`, 10 credits) only when Parlay
  API is unconfigured, errors, sits below its floor, or returns zero rows, provided at least 25 credits remain
  (`refresh.TheOddsAPIFallbackFloor`).
