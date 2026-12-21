package oddsync

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// oddsKey identifies one book's price for one selection across providers.
// Primary rows (!IsAlt) omit lineKey so lock-time enrichment can adopt linked
// lines; alternate rows (IsAlt) include the exact lineKey so enrichment never
// collides with or overwrites stored alternate rungs.
type oddsKey struct {
	gameID     string
	book       string
	marketType string
	team       string
	playerName string
	side       string
	isAlt      bool
	lineKey    string
}

func oddsRowKey(row db.Odds) oddsKey {
	lineKey := ""
	if row.IsAlt {
		lineKey = db.FormatLineKey(row.Line)
	}
	return oddsKey{
		gameID:     row.GameID,
		book:       row.Book,
		marketType: row.MarketType,
		team:       row.Team,
		playerName: db.NormalizePlayerName(row.PlayerName),
		side:       row.Side,
		isAlt:      row.IsAlt,
		lineKey:    lineKey,
	}
}

func oddsExactLineKey(row db.Odds) oddsKey {
	return oddsKey{
		gameID:     row.GameID,
		book:       row.Book,
		marketType: row.MarketType,
		team:       row.Team,
		playerName: db.NormalizePlayerName(row.PlayerName),
		side:       row.Side,
		lineKey:    db.FormatLineKey(row.Line),
	}
}

// dropAltRowsMatchingPrimary removes any IsAlt row whose exact line collides
// with a primary (!IsAlt) row in rows so UpsertOdds (whose PK includes line_key
// but not is_alt) never lets a stale alt row overwrite a moved primary row.
func dropAltRowsMatchingPrimary(rows []db.Odds) []db.Odds {
	primaryLines := make(map[oddsKey]struct{})
	for _, row := range rows {
		if !row.IsAlt {
			primaryLines[oddsExactLineKey(row)] = struct{}{}
		}
	}
	if len(primaryLines) == 0 {
		return rows
	}
	out := make([]db.Odds, 0, len(rows))
	for _, row := range rows {
		if row.IsAlt {
			if _, dup := primaryLines[oddsExactLineKey(row)]; dup {
				continue
			}
		}
		out = append(out, row)
	}
	return out
}

type gameBook struct {
	gameID string
	book   string
}

// MergeOdds merges a secondary provider's rows into the primary provider's
// rows. A primary row with no link (or a FanDuel row with a non-42 marketId
// prefix when secondary carries a preferred 42.* link) adopts the secondary
// row's link and IDs; if the line differs, it also adopts the secondary line and
// price so the stored line matches the deep link. A linked primary row keeps
// its line, price, and link. Secondary-only selections are appended.
func MergeOdds(primary, secondary []db.Odds) []db.Odds {
	if len(primary) == 0 {
		return dropAltRowsMatchingPrimary(append([]db.Odds(nil), secondary...))
	}
	if len(secondary) == 0 {
		return dropAltRowsMatchingPrimary(append([]db.Odds(nil), primary...))
	}

	rows := append([]db.Odds(nil), primary...)
	index := make(map[oddsKey]int, len(rows))
	for i, row := range rows {
		index[oddsRowKey(row)] = i
	}

	// A book's event ID belongs to the game, not one selection, so backfill it
	// on every primary row for that game and book.
	eventSids := make(map[gameBook]string, len(secondary))
	for _, row := range secondary {
		if row.EventSid != nil && *row.EventSid != "" {
			eventSids[gameBook{gameID: row.GameID, book: row.Book}] = *row.EventSid
		}
	}
	for i := range rows {
		if rows[i].EventSid != nil {
			continue
		}
		if eventSid, ok := eventSids[gameBook{gameID: rows[i].GameID, book: rows[i].Book}]; ok {
			rows[i].EventSid = &eventSid
		}
	}

	for _, sec := range secondary {
		i, ok := index[oddsRowKey(sec)]
		if !ok {
			rows = append(rows, sec)
			index[oddsRowKey(sec)] = len(rows) - 1
			continue
		}

		prim := &rows[i]
		primLink, secLink := "", ""
		if prim.Link != nil {
			primLink = *prim.Link
		}
		if sec.Link != nil {
			secLink = *sec.Link
		}
		switch {
		case (prim.Link == nil && sec.Link != nil) || odds.PreferFanDuelLink(prim.Book, primLink, secLink):
			prim.Link = sec.Link
			prim.Sid = sec.Sid
			if sec.EventSid != nil {
				prim.EventSid = sec.EventSid
			}
			if !db.SameLine(prim.Line, sec.Line) {
				prim.Line = sec.Line
				prim.Price = sec.Price
			}
		case prim.Link != nil:
			if prim.Sid == nil && db.SameLine(prim.Line, sec.Line) {
				prim.Sid = sec.Sid
			}
			if prim.EventSid == nil {
				prim.EventSid = sec.EventSid
			}
		}
	}
	return dropAltRowsMatchingPrimary(rows)
}

// MergeEnrichedOdds merges freshly fetched lock-time enrichment rows into
// existing stored rows. Unlike MergeOdds (which prefers primary when both
// providers are fetched together), incoming enriched rows are fresher than
// stored rows, so an incoming row with a link updates the stored link, sid,
// line, and price unless it would downgrade a preferred FanDuel 42.* link on
// an unchanged line.
func MergeEnrichedOdds(existing, incoming []db.Odds) []db.Odds {
	if len(existing) == 0 {
		return dropAltRowsMatchingPrimary(append([]db.Odds(nil), incoming...))
	}
	if len(incoming) == 0 {
		return dropAltRowsMatchingPrimary(append([]db.Odds(nil), existing...))
	}

	rows := append([]db.Odds(nil), existing...)
	index := make(map[oddsKey]int, len(rows))
	for i, row := range rows {
		index[oddsRowKey(row)] = i
	}

	eventSids := make(map[gameBook]string, len(incoming))
	for _, row := range incoming {
		if row.EventSid != nil && *row.EventSid != "" {
			eventSids[gameBook{gameID: row.GameID, book: row.Book}] = *row.EventSid
		}
	}
	for i := range rows {
		if eventSid, ok := eventSids[gameBook{gameID: rows[i].GameID, book: rows[i].Book}]; ok {
			rows[i].EventSid = &eventSid
		}
	}

	for _, inc := range incoming {
		i, ok := index[oddsRowKey(inc)]
		if !ok {
			rows = append(rows, inc)
			index[oddsRowKey(inc)] = len(rows) - 1
			continue
		}

		cur := &rows[i]
		incLink := ""
		if inc.Link != nil {
			incLink = strings.TrimSpace(*inc.Link)
		}
		if incLink != "" {
			curLink := ""
			if cur.Link != nil {
				curLink = strings.TrimSpace(*cur.Link)
			}
			// Keep an existing 42.* FanDuel link only when the line did not move
			// and the incoming link carries a non-preferred prefix.
			if cur.Book == "fanduel" &&
				odds.HasPreferredFanDuelPrefix(curLink) &&
				!odds.HasPreferredFanDuelPrefix(incLink) &&
				db.SameLine(cur.Line, inc.Line) {
				if inc.EventSid != nil {
					cur.EventSid = inc.EventSid
				}
				continue
			}
			cur.Link = inc.Link
			cur.Sid = inc.Sid
			cur.Line = inc.Line
			cur.Price = inc.Price
			if inc.EventSid != nil {
				cur.EventSid = inc.EventSid
			}
			continue
		}
		if inc.Sid != nil && strings.TrimSpace(*inc.Sid) != "" && db.SameLine(cur.Line, inc.Line) {
			cur.Sid = inc.Sid
		}
		if inc.EventSid != nil {
			cur.EventSid = inc.EventSid
		}
	}
	return dropAltRowsMatchingPrimary(rows)
}
