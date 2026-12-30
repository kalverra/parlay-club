package web

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

type pickField int

const (
	fieldQ pickField = iota
	fieldGroup
	fieldCat
	fieldTeam
	fieldWindow
	fieldSignal
	fieldRisk
	fieldBuild
	fieldSort
	fieldGame
	fieldEligible
	fieldBoostBook
	fieldBoostPct
	fieldBoostType
	fieldBoostMinLegs
	fieldBoostMinOdds
	fieldBoostMinLegOdd
	fieldBoostGame
)

type pickFieldDef struct {
	field pickField
	param string
	get   func(pickState) string
	set   func(*pickState, string)
}

var pickFields = []pickFieldDef{
	{
		field: fieldQ,
		param: "q",
		get:   func(s pickState) string { return s.Q },
		set:   func(s *pickState, v string) { s.Q = strings.TrimSpace(v) },
	},
	{
		field: fieldGroup,
		param: "group",
		get:   func(s pickState) string { return string(s.GroupBy) },
		set: func(s *pickState, v string) {
			g := board.GroupBy(strings.TrimSpace(v))
			if knownGroupBy(g) {
				s.GroupBy = g
			} else {
				s.GroupBy = ""
			}
		},
	},
	{
		field: fieldCat,
		param: "cat",
		get:   func(s pickState) string { return string(s.Category) },
		set: func(s *pickState, v string) {
			c := board.Category(strings.TrimSpace(v))
			if knownCategory(c) {
				s.Category = c
			} else {
				s.Category = ""
			}
		},
	},
	{
		field: fieldTeam,
		param: "tf",
		get:   func(s pickState) string { return s.Team },
		set:   func(s *pickState, v string) { s.Team = strings.TrimSpace(v) },
	},
	{
		field: fieldWindow,
		param: "win",
		get:   func(s pickState) string { return string(s.Window) },
		set: func(s *pickState, v string) {
			w := board.Window(strings.TrimSpace(v))
			if knownWindow(w) {
				s.Window = w
			} else {
				s.Window = ""
			}
		},
	},
	{
		field: fieldSignal,
		param: "sig",
		get:   func(s pickState) string { return string(s.Signal) },
		set: func(s *pickState, v string) {
			s.Signal = board.ParseSignalFilter(v)
		},
	},
	{
		field: fieldRisk,
		param: "risk",
		get: func(s pickState) string {
			if s.RiskMode == "" || s.RiskMode == board.RiskBalanced {
				return ""
			}
			return string(s.RiskMode)
		},
		set: func(s *pickState, v string) {
			s.RiskMode = board.ParseRiskMode(v)
		},
	},
	{
		field: fieldBuild,
		param: "build",
		get: func(s pickState) string {
			if s.Build {
				return "1"
			}
			return ""
		},
		set: func(s *pickState, v string) {
			raw := strings.TrimSpace(v)
			s.Build = raw == "1" || strings.EqualFold(raw, "true")
		},
	},
	{
		field: fieldSort,
		param: "sort",
		get:   func(s pickState) string { return string(s.Sort) },
		set: func(s *pickState, v string) {
			sort := board.Sort(strings.TrimSpace(v))
			if knownSort(sort) {
				s.Sort = sort
			} else {
				s.Sort = ""
			}
		},
	},
	{
		field: fieldGame,
		param: "game",
		get:   func(s pickState) string { return s.GameID },
		set:   func(s *pickState, v string) { s.GameID = strings.TrimSpace(v) },
	},
	{
		field: fieldEligible,
		param: "eligible",
		get: func(s pickState) string {
			if s.Eligible {
				return "1"
			}
			return ""
		},
		set: func(s *pickState, v string) {
			raw := strings.TrimSpace(v)
			s.Eligible = raw == "1" || strings.EqualFold(raw, "true")
		},
	},
	{
		field: fieldBoostBook,
		param: "bb",
		get:   func(s pickState) string { return s.Boost.NormalizedBook() },
		set:   func(s *pickState, v string) { s.Boost.Book = (board.BoostGoal{Book: v}).NormalizedBook() },
	},
	{
		field: fieldBoostPct,
		param: "bp",
		get: func(s pickState) string {
			if s.Boost.BoostPct <= 0 {
				return ""
			}
			return strconv.FormatFloat(s.Boost.BoostPct, 'f', -1, 64)
		},
		set: func(s *pickState, v string) {
			raw := strings.TrimSpace(v)
			if raw == "" {
				s.Boost.BoostPct = 0
				return
			}
			pct, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(pct) || math.IsInf(pct, 0) || pct <= 0 {
				s.Boost.BoostPct = 0
				return
			}
			if pct > maxBoostPct {
				pct = maxBoostPct
			}
			s.Boost.BoostPct = pct
		},
	},
	{
		field: fieldBoostType,
		param: "bt",
		get: func(s pickState) string {
			typ := s.Boost.NormalizedType()
			if typ == board.BoostAny {
				return ""
			}
			return string(typ)
		},
		set: func(s *pickState, v string) {
			typ := board.ParseBoostType(v)
			if typ == board.BoostAny {
				s.Boost.Type = ""
				return
			}
			s.Boost.Type = typ
		},
	},
	{
		field: fieldBoostMinLegs,
		param: "bl",
		get: func(s pickState) string {
			if s.Boost.MinLegs <= 0 {
				return ""
			}
			return strconv.Itoa(s.Boost.MinLegs)
		},
		set: func(s *pickState, v string) {
			raw := strings.TrimSpace(v)
			if raw == "" {
				s.Boost.MinLegs = 0
				return
			}
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				s.Boost.MinLegs = 0
				return
			}
			if n > maxBoostMinLegs {
				n = maxBoostMinLegs
			}
			s.Boost.MinLegs = n
		},
	},
	{
		field: fieldBoostMinOdds,
		param: "bo",
		get: func(s pickState) string {
			if s.Boost.MinCombinedOdd == 0 {
				return ""
			}
			return strconv.Itoa(s.Boost.MinCombinedOdd)
		},
		set: func(s *pickState, v string) { s.Boost.MinCombinedOdd = parseBoostAmericanOdds(v) },
	},
	{
		field: fieldBoostMinLegOdd,
		param: "blo",
		get: func(s pickState) string {
			if s.Boost.MinLegOdd == 0 {
				return ""
			}
			return strconv.Itoa(s.Boost.MinLegOdd)
		},
		set: func(s *pickState, v string) { s.Boost.MinLegOdd = parseBoostAmericanOdds(v) },
	},
	{
		field: fieldBoostGame,
		param: "bg",
		get:   func(s pickState) string { return strings.TrimSpace(s.Boost.RequiredGameID) },
		set:   func(s *pickState, v string) { s.Boost.RequiredGameID = strings.TrimSpace(v) },
	},
}

const (
	maxBoostPct          = 500
	maxBoostMinLegs      = 20
	minBoostAmericanOdds = 100
	maxBoostAmericanOdds = 100000
)

func parseBoostAmericanOdds(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	odds, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0
	}
	if odds > -minBoostAmericanOdds && odds < minBoostAmericanOdds {
		return 0
	}
	if odds > maxBoostAmericanOdds {
		return maxBoostAmericanOdds
	}
	if odds < -maxBoostAmericanOdds {
		return -maxBoostAmericanOdds
	}
	return odds
}

func isBoostField(field pickField) bool {
	switch field {
	case fieldBoostBook,
		fieldBoostPct,
		fieldBoostType,
		fieldBoostMinLegs,
		fieldBoostMinOdds,
		fieldBoostMinLegOdd,
		fieldBoostGame:
		return true
	default:
		return false
	}
}

// pickState holds every filter, sort, search, boost goal, and game selection for the pick board.
type pickState struct {
	board.Query
	Eligible bool
	RiskMode board.RiskMode
	Boost    board.BoostGoal
	// Build marks a request entered through /build so full-page URL pushes
	// stay on /build?slip_id=... instead of jumping to /slips/{id}/pick.
	Build bool
}

// riskMode returns the effective Finish style, defaulting zero-valued states to
// Balanced so tests and handlers never hand the shelf an empty risk mode.
func (s pickState) riskMode() board.RiskMode {
	if s.RiskMode == "" {
		return board.RiskBalanced
	}
	return s.RiskMode
}

func pickEligibleAllowed(slip db.Slip) bool {
	return slip.Mode.IsVersus() && slip.Rules.ChanceRule == db.ChanceRulePerLeg
}

// parsePickState reads the pick board state from the URL or submitted form,
// dropping unknown enum values and clearing Eligible unless the slip supports it.
func parsePickState(r *http.Request, slip db.Slip, now time.Time) pickState {
	value := func(key string) string {
		if raw := r.URL.Query().Get(key); raw != "" {
			return raw
		}
		if r.PostForm != nil {
			return r.PostForm.Get(key)
		}
		return ""
	}
	s := pickState{Now: now}
	for _, f := range pickFields {
		f.set(&s, value(f.param))
	}
	if !pickEligibleAllowed(slip) {
		s.Eligible = false
	}
	return s
}

func (s pickState) With(field pickField, value string) pickState {
	for _, f := range pickFields {
		if f.field == field {
			f.set(&s, value)
			break
		}
	}
	return s
}

func (s pickState) OpenGame(id string) pickState {
	id = strings.TrimSpace(id)
	if id != s.GameID {
		s.Team = ""
	}
	s.GameID = id
	return s
}

func (s pickState) Back() pickState {
	s.GameID = ""
	s.GroupBy = ""
	s.Category = ""
	s.Team = ""
	s.Sort = ""
	return s
}

func (s pickState) ForSlate() pickState {
	s.Team = ""
	s.Eligible = false
	return s
}

func (s pickState) WithBoost(goal board.BoostGoal) pickState {
	s.Boost = board.BoostGoal{
		Book:           goal.NormalizedBook(),
		BoostPct:       goal.BoostPct,
		Type:           goal.NormalizedType(),
		MinLegs:        goal.MinLegs,
		MinCombinedOdd: goal.MinCombinedOdd,
		MinLegOdd:      goal.MinLegOdd,
		RequiredGameID: strings.TrimSpace(goal.RequiredGameID),
	}
	if s.Boost.Type == board.BoostAny {
		s.Boost.Type = ""
	}
	return s
}

// NonBoostHiddenFields returns every state field except q and the boost fields
// so the Boost Goal form preserves search/filter state while overwriting boost params.
func (s pickState) NonBoostHiddenFields() []PickHiddenField {
	fields := make([]PickHiddenField, 0, len(pickFields))
	for _, f := range pickFields {
		if f.field == fieldQ || isBoostField(f.field) {
			continue
		}
		fields = append(fields, PickHiddenField{
			Name:  f.param,
			Value: f.get(s),
		})
	}
	return fields
}

// PickHiddenField is one hidden input in #pick-state or the swap sheet form.
type PickHiddenField struct {
	Name  string
	Value string
}

// HiddenFields returns every state field except q in table order, so forms and
// the out-of-band #pick-state block share one field list.
func (s pickState) HiddenFields() []PickHiddenField {
	fields := make([]PickHiddenField, 0, len(pickFields)-1)
	for _, f := range pickFields {
		if f.field == fieldQ {
			continue
		}
		fields = append(fields, PickHiddenField{
			Name:  f.param,
			Value: f.get(s),
		})
	}
	return fields
}

func (s pickState) values() url.Values {
	values := url.Values{}
	for _, f := range pickFields {
		if v := f.get(s); v != "" {
			values.Set(f.param, v)
		}
	}
	return values
}

func (s pickState) encodeURL(base string) string {
	if encoded := s.values().Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func (s pickState) ResultsURL(slipID int64) string {
	return s.encodeURL(fmt.Sprintf("/slips/%d/pick/results", slipID))
}

func (s pickState) DetailURL(slipID int64) string {
	return s.encodeURL(fmt.Sprintf("/slips/%d/pick/detail", slipID))
}

func (s pickState) PageURL(slipID int64) string {
	if s.Build {
		values := s.values()
		values.Del("build")
		if slipID > 0 {
			values.Set("slip_id", strconv.FormatInt(slipID, 10))
		}
		if encoded := values.Encode(); encoded != "" {
			return "/build?" + encoded
		}
		return "/build"
	}
	return s.encodeURL(fmt.Sprintf("/slips/%d/pick", slipID))
}

// SwapURL names one row for the swap sheet, keeping the current state so the
// results come back the same way after the swap.
func (s pickState) SwapURL(slipID int64, row PickRowView) string {
	values := s.values()
	values.Set("game_id", row.GameID)
	values.Set("market", row.Market)
	values.Set("team", row.Team)
	values.Set("player_name", row.PlayerName)
	values.Set("player_id", row.PlayerID)
	values.Set("side", row.Side)
	values.Set("line", row.Line)
	values.Set("odds", strconv.Itoa(row.Odds))
	values.Set("text", row.Text)
	if row.IsAlt {
		values.Set("is_alt", "1")
	}
	return fmt.Sprintf("/slips/%d/pick/swap?%s", slipID, values.Encode())
}

func knownGroupBy(groupBy board.GroupBy) bool {
	if groupBy == "" {
		return true
	}
	return slices.Contains(board.DetailGroupBys, groupBy)
}

func knownCategory(category board.Category) bool {
	if category == "" {
		return true
	}
	return slices.Contains(board.Categories, category)
}

func knownWindow(window board.Window) bool {
	if window == "" {
		return true
	}
	return slices.Contains(board.Windows, window)
}

func knownSort(sort board.Sort) bool {
	if sort == "" {
		return true
	}
	return slices.Contains(board.DetailSorts, sort)
}
