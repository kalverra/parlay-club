package web

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNavTabsStayWithinTheBarCap(t *testing.T) {
	t.Parallel()

	require.LessOrEqual(t, len(navTabs), maxNavTabs, "the bottom bar must not exceed maxNavTabs")
}
