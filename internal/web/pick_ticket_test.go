package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatTicketChance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		prob float64
		want string
	}{
		{name: "below half a percent", prob: 0.004, want: "<1%"},
		{name: "at half a percent", prob: 0.005, want: "1%"},
		{name: "even money", prob: 0.5, want: "50%"},
		{name: "slightly over half", prob: 0.52, want: "52%"},
		{name: "zero has no chance", prob: 0, want: ""},
		{name: "certain", prob: 1, want: "100%"},
		{name: "above ninety-nine", prob: 0.999, want: ">99%"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, formatTicketChance(tc.prob))
		})
	}
}
