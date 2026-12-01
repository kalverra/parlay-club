package replay

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestComputeLegLineMove(t *testing.T) {
	t.Parallel()

	line545 := 54.5
	line555 := 55.5
	leg := db.Leg{
		GameID:     new("g1"),
		MarketType: "REC_YDS",
		Team:       new("BUF"),
		PlayerName: new("Khalil Shakir"),
		Side:       new("OVER"),
		Line:       &line545,
		Odds:       -115,
	}

	t.Run("same book matched uniquely at creation", func(t *testing.T) {
		t.Parallel()

		creation := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -115,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -110,
			},
		}
		preKickoff := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -125,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -110,
			},
		}

		got := computeLegLineMove(leg, creation, preKickoff)
		require.NotNil(t, got)
		want := parlay.ImpliedProb(-125) - parlay.ImpliedProb(-115)
		assert.InDelta(t, want, *got, 1e-9)
	})

	t.Run("consensus fallback when multiple books match creation price", func(t *testing.T) {
		t.Parallel()

		tieLeg := leg
		tieLeg.Odds = -110
		creation := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -110,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -110,
			},
		}
		preKickoff := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -120,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -130,
			},
		}

		got := computeLegLineMove(tieLeg, creation, preKickoff)
		require.NotNil(t, got)
		consensus := (parlay.ImpliedProb(-120) + parlay.ImpliedProb(-130)) / 2
		want := consensus - parlay.ImpliedProb(-110)
		assert.InDelta(t, want, *got, 1e-9)
	})

	t.Run("consensus fallback when no creation snapshot", func(t *testing.T) {
		t.Parallel()

		preKickoff := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -125,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -105,
			},
		}

		got := computeLegLineMove(leg, nil, preKickoff)
		require.NotNil(t, got)
		consensus := (parlay.ImpliedProb(-125) + parlay.ImpliedProb(-105)) / 2
		want := consensus - parlay.ImpliedProb(-115)
		assert.InDelta(t, want, *got, 1e-9)
	})

	t.Run("mismatched line skipped", func(t *testing.T) {
		t.Parallel()

		creation := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line545, Price: -115,
			},
		}
		preKickoff := []db.Odds{
			{
				GameID: "g1", Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line555, Price: -110,
			},
			{
				GameID: "g1", Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: &line555, Price: -110,
			},
		}

		got := computeLegLineMove(leg, creation, preKickoff)
		assert.Nil(t, got)
	})
}
