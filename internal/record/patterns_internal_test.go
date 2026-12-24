package record

import "testing"

func TestPatternStandoutSentences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		row       ProfilePattern
		direction string
		want      string
	}{
		{
			name: "bet type beat",
			row: ProfilePattern{
				Key: patternKeyPassing, Kind: PatternKindBetType, Label: "Passing props",
			},
			direction: StandoutDirectionBeat,
			want:      "Passing props are treating you well: 2-9.",
		},
		{
			name: "bet type trail",
			row: ProfilePattern{
				Key: patternKeySpreads, Kind: PatternKindBetType, Label: "Spreads",
			},
			direction: StandoutDirectionTrail,
			want:      "Spreads are not your friend: 2-9.",
		},
		{
			name: "favorites beat",
			row: ProfilePattern{
				Key: patternKeyFavorites, Kind: PatternKindFavorite, Label: "Favorites",
			},
			direction: StandoutDirectionBeat,
			want:      "Favorites are treating you well: 2-9.",
		},
		{
			name: "favorites trail",
			row: ProfilePattern{
				Key: patternKeyFavorites, Kind: PatternKindFavorite, Label: "Favorites",
			},
			direction: StandoutDirectionTrail,
			want:      "Favorites are burning you: 2-9.",
		},
		{
			name: "underdogs beat",
			row: ProfilePattern{
				Key: patternKeyUnderdogs, Kind: PatternKindFavorite, Label: "Underdogs",
			},
			direction: StandoutDirectionBeat,
			want:      "Underdogs are treating you well: 2-9.",
		},
		{
			name: "underdogs trail",
			row: ProfilePattern{
				Key: patternKeyUnderdogs, Kind: PatternKindFavorite, Label: "Underdogs",
			},
			direction: StandoutDirectionTrail,
			want:      "Underdogs are not your friend: 2-9.",
		},
		{
			name: "overs beat",
			row: ProfilePattern{
				Key: patternKeyOvers, Kind: PatternKindOverUnder, Label: "Overs",
			},
			direction: StandoutDirectionBeat,
			want:      "Overs are treating you well: 2-9.",
		},
		{
			name: "overs trail",
			row: ProfilePattern{
				Key: patternKeyOvers, Kind: PatternKindOverUnder, Label: "Overs",
			},
			direction: StandoutDirectionTrail,
			want:      "Overs are not your friend: 2-9.",
		},
		{
			name: "unders beat",
			row: ProfilePattern{
				Key: patternKeyUnders, Kind: PatternKindOverUnder, Label: "Unders",
			},
			direction: StandoutDirectionBeat,
			want:      "Unders are treating you well: 2-9.",
		},
		{
			name: "unders trail",
			row: ProfilePattern{
				Key: patternKeyUnders, Kind: PatternKindOverUnder, Label: "Unders",
			},
			direction: StandoutDirectionTrail,
			want:      "Unders are not your friend: 2-9.",
		},
		{
			name: "kickoff TNF beat",
			row: ProfilePattern{
				Key: "kickoff:TNF", Kind: PatternKindKickoff, Label: "Thursday night",
			},
			direction: StandoutDirectionBeat,
			want:      "You own Thursday nights: 2-9.",
		},
		{
			name: "kickoff TNF trail",
			row: ProfilePattern{
				Key: "kickoff:TNF", Kind: PatternKindKickoff, Label: "Thursday night",
			},
			direction: StandoutDirectionTrail,
			want:      "Thursday nights are not your friend: 2-9.",
		},
		{
			name: "kickoff Saturday trail",
			row: ProfilePattern{
				Key: "kickoff:Sat", Kind: PatternKindKickoff, Label: "Saturday",
			},
			direction: StandoutDirectionTrail,
			want:      "Saturdays are not your friend: 2-9.",
		},
		{
			name: "kickoff international trail",
			row: ProfilePattern{
				Key: "kickoff:Intl", Kind: PatternKindKickoff, Label: "Intl",
			},
			direction: StandoutDirectionTrail,
			want:      "The international window is not your friend: 2-9.",
		},
		{
			name: "kickoff early beat",
			row: ProfilePattern{
				Key: "kickoff:Early", Kind: PatternKindKickoff, Label: "Early",
			},
			direction: StandoutDirectionBeat,
			want:      "You own the early slate: 2-9.",
		},
		{
			name: "kickoff late trail",
			row: ProfilePattern{
				Key: "kickoff:Late", Kind: PatternKindKickoff, Label: "Late",
			},
			direction: StandoutDirectionTrail,
			want:      "The late slate is not your friend: 2-9.",
		},
		{
			name: "kickoff Sunday night beat",
			row: ProfilePattern{
				Key: "kickoff:SNF", Kind: PatternKindKickoff, Label: "Sunday night",
			},
			direction: StandoutDirectionBeat,
			want:      "You own Sunday nights: 2-9.",
		},
		{
			name: "kickoff Monday night trail",
			row: ProfilePattern{
				Key: "kickoff:MNF", Kind: PatternKindKickoff, Label: "Monday night",
			},
			direction: StandoutDirectionTrail,
			want:      "Monday nights are not your friend: 2-9.",
		},
		{
			name: "kickoff weekday beat",
			row: ProfilePattern{
				Key: "kickoff:Tue", Kind: PatternKindKickoff, Label: "Tuesday",
			},
			direction: StandoutDirectionBeat,
			want:      "You own Tuesdays: 2-9.",
		},
		{
			name: "kickoff weekday trail",
			row: ProfilePattern{
				Key: "kickoff:Tue", Kind: PatternKindKickoff, Label: "Tuesday",
			},
			direction: StandoutDirectionTrail,
			want:      "Tuesdays are not your friend: 2-9.",
		},
		{
			name: "recent form has no standout sentence",
			row: ProfilePattern{
				Key: patternKeyLast10, Kind: PatternKindRecent, Label: "Last 10 decided legs",
			},
			direction: StandoutDirectionBeat,
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := patternStandoutSentence(tt.row, tt.direction, "2-9"); got != tt.want {
				t.Fatalf("patternStandoutSentence() = %q, want %q", got, tt.want)
			}
		})
	}
}
