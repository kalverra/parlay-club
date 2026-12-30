package web_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestPageTabs(t *testing.T) {
	t.Parallel()

	groups := []webui.GroupOption{
		{ID: 4, Name: "Just me"},
		{ID: 7, Name: "Sunday Parlay Club", Current: true},
	}
	tests := []struct {
		name  string
		tab   webui.Tab
		href  string
		group []webui.GroupOption
	}{
		{"week", webui.TabWeek, "/groups/7/week", groups},
		{"live", webui.TabLive, "/live", nil},
		{"research", webui.TabResearch, "/build", nil},
		{"groups", webui.TabGroups, "", nil},
		{"pickem", webui.TabPickEm, "", nil},
		{"record", webui.TabRecord, "", nil},
		{"docs", webui.TabDocs, "", nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tabs := webui.Page{Tab: test.tab, Groups: test.group}.Tabs()
			require.Len(t, tabs, 3)
			require.LessOrEqual(t, len(tabs), 5, "the bottom bar never grows past five tabs")

			labels := make([]string, 0, len(tabs))
			currents := 0
			for _, tab := range tabs {
				labels = append(labels, tab.Label)
				if tab.Current {
					currents++
					assert.Equal(t, test.tab, tab.Tab)
					assert.Equal(t, test.href, tab.Href)
				}
			}

			assert.Equal(t, []string{"Week", "Live", "Build"}, labels)
			if test.href == "" {
				assert.Zero(t, currents, "a tab outside the bar never falsely marks a tab current")
			} else {
				assert.Equal(t, 1, currents)
			}
		})
	}
}

func TestWeekTabFallsBackToTheGroupList(t *testing.T) {
	t.Parallel()

	for _, tab := range (webui.Page{Tab: webui.TabWeek}).Tabs() {
		if tab.Tab == webui.TabWeek {
			assert.Equal(t, "/", tab.Href)
		}
	}
}

func TestInitials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"one word", "adam", "A"},
		{"two words", "Adam Hamrick", "AH"},
		{"extra spaces", "  jane   doe ", "JD"},
		{"hyphenated", "Jean-Luc Picard", "JP"},
		{"three words", "Mary Jane Watson", "MJ"},
		{"empty", "", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, webui.Initials(test.input))
		})
	}
}
