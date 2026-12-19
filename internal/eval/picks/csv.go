package picks

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

var requiredColumns = []string{"source", "picker", "format", "season", "week"}

var knownColumns = map[string]struct{}{
	"source":      {},
	"picker":      {},
	"format":      {},
	"season":      {},
	"week":        {},
	"player":      {},
	"team":        {},
	"season_type": {},
	"position":    {},
	"market":      {},
	"side":        {},
	"line":        {},
	"odds":        {},
	"modifier":    {},
	"slip_id":     {},
	"slip_type":   {},
	"posted_at":   {},
	"notes":       {},
}

// ParseCSV parses and validates a header-driven external picks CSV. Comment
// lines starting with '#' and blank lines are skipped. Column order does not
// matter, and unknown or duplicate columns return an error with line numbers.
func ParseCSV(r io.Reader) ([]Pick, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	header, err := cr.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("csv is empty: missing header row")
		}
		return nil, fmt.Errorf("read csv header: %w", err)
	}
	headerLine, _ := cr.FieldPos(0)
	colIdx, err := parseHeader(header, headerLine)
	if err != nil {
		return nil, err
	}

	var picks []Pick
	for {
		rec, err := cr.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("read csv row: %w", err)
		}
		lineNum, _ := cr.FieldPos(0)
		if isBlankRecord(rec) {
			continue
		}
		if len(rec) != len(header) {
			return nil, fmt.Errorf("line %d: got %d columns, want %d", lineNum, len(rec), len(header))
		}
		pick, err := parseRow(rec, colIdx, lineNum)
		if err != nil {
			return nil, err
		}
		picks = append(picks, pick)
	}

	return picks, nil
}

func parseHeader(header []string, lineNum int) (map[string]int, error) {
	colIdx := make(map[string]int, len(header))
	for i, raw := range header {
		name := strings.ToLower(strings.TrimSpace(raw))
		if i == 0 {
			name = strings.TrimPrefix(name, "\ufeff")
		}
		if name == "" {
			return nil, fmt.Errorf("line %d: empty column name at position %d", lineNum, i+1)
		}
		if _, ok := knownColumns[name]; !ok {
			return nil, fmt.Errorf("line %d: unknown column %q", lineNum, raw)
		}
		if _, dup := colIdx[name]; dup {
			return nil, fmt.Errorf("line %d: duplicate column %q", lineNum, name)
		}
		colIdx[name] = i
	}
	for _, req := range requiredColumns {
		if _, ok := colIdx[req]; !ok {
			return nil, fmt.Errorf("line %d: missing required column %q", lineNum, req)
		}
	}
	return colIdx, nil
}

func isBlankRecord(rec []string) bool {
	for _, field := range rec {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}

func field(rec []string, colIdx map[string]int, name string) string {
	idx, ok := colIdx[name]
	if !ok || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}

func parseRow(rec []string, colIdx map[string]int, lineNum int) (Pick, error) {
	source := strings.ToLower(field(rec, colIdx, "source"))
	if source == "" {
		return Pick{}, fmt.Errorf("line %d: source is required", lineNum)
	}
	picker := field(rec, colIdx, "picker")
	if picker == "" {
		return Pick{}, fmt.Errorf("line %d: picker is required", lineNum)
	}
	format := strings.ToLower(field(rec, colIdx, "format"))
	if format == "" {
		return Pick{}, fmt.Errorf("line %d: format is required", lineNum)
	}

	seasonStr := field(rec, colIdx, "season")
	season, err := strconv.Atoi(seasonStr)
	if err != nil || season < 1999 || season > 2100 {
		return Pick{}, fmt.Errorf("line %d: invalid season %q", lineNum, seasonStr)
	}

	weekStr := field(rec, colIdx, "week")
	week, err := strconv.Atoi(weekStr)
	if err != nil || week < 1 || week > 22 {
		return Pick{}, fmt.Errorf("line %d: invalid week %q (want 1-22)", lineNum, weekStr)
	}

	seasonType := SeasonTypeRegular
	if stStr := field(rec, colIdx, "season_type"); stStr != "" {
		st, err := strconv.Atoi(stStr)
		if err != nil || (st != SeasonTypeRegular && st != SeasonTypePostseason) {
			return Pick{}, fmt.Errorf("line %d: invalid season_type %q (want 2 or 3)", lineNum, stStr)
		}
		seasonType = st
	}

	player := field(rec, colIdx, "player")
	team := strings.ToUpper(field(rec, colIdx, "team"))

	position := strings.ToUpper(field(rec, colIdx, "position"))
	if position != "" && !isValidPosition(position) {
		return Pick{}, fmt.Errorf("line %d: invalid position %q", lineNum, position)
	}

	market := strings.ToUpper(field(rec, colIdx, "market"))
	if market != "" && !isValidMarket(market) {
		return Pick{}, fmt.Errorf("line %d: invalid market %q", lineNum, market)
	}

	rawSide := strings.ToUpper(field(rec, colIdx, "side"))
	var side string
	if rawSide != "" {
		var ok bool
		side, ok = normalizeSide(rawSide)
		if !ok {
			return Pick{}, fmt.Errorf("line %d: invalid side %q", lineNum, rawSide)
		}
	}

	var line *float64
	if lineStr := field(rec, colIdx, "line"); lineStr != "" {
		var err error
		line, err = parseFiniteFloat(lineStr)
		if err != nil {
			return Pick{}, fmt.Errorf("line %d: invalid line %q", lineNum, lineStr)
		}
	}

	var odds int
	if oddsStr := field(rec, colIdx, "odds"); oddsStr != "" {
		var err error
		odds, err = parseAmericanOdds(oddsStr)
		if err != nil {
			return Pick{}, fmt.Errorf("line %d: invalid odds %q", lineNum, oddsStr)
		}
	}

	rawMod := strings.ToLower(field(rec, colIdx, "modifier"))
	modifier, ok := normalizeModifier(rawMod)
	if !ok {
		return Pick{}, fmt.Errorf("line %d: invalid modifier %q", lineNum, rawMod)
	}

	slipID := field(rec, colIdx, "slip_id")
	slipType := strings.ToLower(field(rec, colIdx, "slip_type"))
	notes := field(rec, colIdx, "notes")

	var postedAt time.Time
	if postedStr := field(rec, colIdx, "posted_at"); postedStr != "" {
		postedAt, err = parsePostedAt(postedStr)
		if err != nil {
			return Pick{}, fmt.Errorf("line %d: invalid posted_at %q (want YYYY-MM-DD or RFC 3339)", lineNum, postedStr)
		}
	}

	if err := validatePickRules(lineNum, format, player, team, market, side, line); err != nil {
		return Pick{}, err
	}

	return Pick{
		Row:        lineNum,
		Source:     source,
		Picker:     picker,
		Format:     format,
		Season:     season,
		Week:       week,
		SeasonType: seasonType,
		Player:     player,
		Team:       team,
		Position:   position,
		Market:     market,
		Side:       side,
		Line:       line,
		Odds:       odds,
		Modifier:   modifier,
		SlipID:     slipID,
		SlipType:   slipType,
		PostedAt:   postedAt,
		Notes:      notes,
	}, nil
}

func parseFiniteFloat(raw string) (*float64, error) {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, errors.New("not a finite number")
	}
	return &v, nil
}

func parseAmericanOdds(raw string) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil || v == 0 {
		return 0, errors.New("must be a non-zero integer")
	}
	return v, nil
}

func validatePickRules(lineNum int, format, player, team, market, side string, line *float64) error {
	if format == FormatStartOfWeek && player == "" {
		return fmt.Errorf("line %d: player is required for format %q", lineNum, format)
	}
	if market == "" {
		return nil
	}
	if isPlayerPropMarket(market) && player == "" {
		return fmt.Errorf("line %d: player is required for market %q", lineNum, market)
	}
	if isTeamMarket(market) && team == "" {
		return fmt.Errorf("line %d: team is required for market %q", lineNum, market)
	}
	if side == "" {
		return fmt.Errorf("line %d: side is required for market %q", lineNum, market)
	}
	if line == nil && market != MarketMoneyline && market != MarketAnytimeTD {
		return fmt.Errorf("line %d: line is required for market %q", lineNum, market)
	}
	return nil
}

func parsePostedAt(raw string) (time.Time, error) {
	if t, err := time.Parse(time.DateOnly, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("unsupported timestamp format")
}
