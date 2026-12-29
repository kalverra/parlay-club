package web

import (
	"fmt"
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
	fieldSort
	fieldGame
	fieldEligible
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
}

// pickState holds every filter, sort, search, and game selection for the pick board.
type pickState struct {
	board.Query
	Eligible bool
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
