package record

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilmRoomAndGlueEaterRuleCopyNamesNonRipOffPicks(t *testing.T) {
	t.Parallel()

	defs := make(map[string]tagDefinition, len(tagCatalog))
	for _, def := range tagCatalog {
		defs[def.key] = def
	}

	for _, tc := range []struct {
		key      string
		won      int
		decided  int
		wantExpl string
	}{
		{key: "film_room_god", won: 3, decided: 4, wantExpl: "Won 3 of 4 picks that weren't a Rip Off (75.0%)."},
		{key: "glue_eater", won: 1, decided: 4, wantExpl: "Won 1 of 4 picks that weren't a Rip Off (25.0%)."},
	} {
		def, ok := defs[tc.key]
		require.True(t, ok)
		assert.Containsf(t, def.rule, "weren't a Rip Off", "%s rule copy", tc.key)
		assert.NotContainsf(t, def.rule, "Good Price or Fair Price", "%s rule copy", tc.key)

		explanation, fired := def.match(MemberRow{}, &memberStats{
			goodFairWon:     tc.won,
			goodFairDecided: tc.decided,
		}, 0)
		require.Truef(t, fired, "%s should fire on the fixture", tc.key)
		assert.Equal(t, tc.wantExpl, explanation)
	}
}
