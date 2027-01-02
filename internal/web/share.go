package web

import (
	"errors"
	"net/http"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
)

// NewShareHandler serves public read-only slip pages at GET /s/{token}
// without authentication, group scoping, or metered refreshes.
func NewShareHandler(deps Dependencies) http.Handler {
	publicDeps := deps
	publicDeps.UserFrom = nil
	publicDeps.GroupsFrom = nil
	publicDeps.GroupFrom = nil
	publicDeps.SetGroup = nil
	publicDeps.Refresh = nil
	publicDeps.Reminders = nil
	publicDeps.Push = nil
	publicDeps.Stream = nil
	if publicDeps.Board == nil && publicDeps.Store != nil {
		publicDeps.Board = board.NewLoader(publicDeps.Store)
	}
	if publicDeps.ReplayCache == nil {
		publicDeps.ReplayCache = replay.NewCache()
	}
	if publicDeps.Record == nil && publicDeps.Store != nil {
		publicDeps.Record = record.New(publicDeps.Store, publicDeps.ReplayCache, publicDeps.Logger)
	}

	h := &slipHandlers{baseHandlers{deps: publicDeps}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.deps.Store == nil || h.deps.Renderer == nil {
			http.NotFound(w, r)
			return
		}

		token := r.PathValue("token")
		if token == "" {
			http.NotFound(w, r)
			return
		}

		slip, err := h.deps.Store.SlipByShareToken(r.Context(), token)
		if err != nil {
			if errors.Is(err, db.ErrSlipNotFound) {
				http.NotFound(w, r)
				return
			}
			h.deps.Logger.Error().Err(err).Msg("load shared slip")
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		data, err := h.buildSlipPage(r.Context(), slip, slipPageOptions{
			includeExtras: true,
			from:          "/s/" + token,
		})
		if err != nil {
			h.deps.Logger.Error().Err(err).Int64("slip_id", slip.ID).Msg("build shared slip view")
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		data.Page = Page{
			Title: slip.Name,
			Theme: ThemeFromRequest(r),
		}
		data.LiveURL = ""
		data.NextKickoffISO = ""
		data.Export = ExportView{}
		data.Highlights = HighlightsView{}
		data.HighlightsURL = ""
		data.Siblings = nil
		data.Next = NextView{}
		if data.Slip != nil {
			data.Slip.Activity = nil
			data.Slip.Siblings = nil
			data.Slip.CanReopen = false
			data.Slip.ReopenConfirm = ""
			data.Slip.ShowPairs = false
			stripSlipReasoning(data.Slip)
			if data.Slip.IsVersusLobby {
				data.Slip.Members = nil
				data.Slip.LockedGames = nil
				data.Slip.LiveGames = nil
				data.Slip.Live = SlipLiveView{}
				data.Slip.Autopsy = SlipAutopsyView{}
				data.Slip.Review = SlipReviewView{}
				data.Slip.Breakdown = SlipCompoundingView{}
				data.Slip.HasCombinedOdds = false
				data.Slip.CombinedOdds = ""
				data.Slip.CombinedDecimal = ""
				data.Slip.CombinedPriceChance = PriceChanceView{}
				data.Slip.CombinedProfitPreview = ""
				data.Slip.Versus = nil
			}
		}

		h.renderPageCtx(r.Context(), w, "share", data)
	})
}
