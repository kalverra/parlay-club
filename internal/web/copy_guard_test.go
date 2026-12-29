package web

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

func TestTemplatesContainNoOneInCopy(t *testing.T) {
	t.Parallel()

	oneIn := regexp.MustCompile(
		`(?i)\b(?:\d+|one|two|three|four|five|six|seven|eight|nine|ten)\s+(?:times\s+)?in\s+(?:\d+|a\s+hundred|hundred|thousand|one|two|three|four|five|six|seven|eight|nine|ten)\b`,
	)
	var checked int
	err := fs.WalkDir(assets.Templates, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}
		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		assert.NotRegexp(t, oneIn, string(data), "%s still shows x-in-y chance copy", path)
		return nil
	})
	require.NoError(t, err)
	assert.Positive(t, checked)

	for _, entry := range glossaryEntries {
		text := fmt.Sprintf("%s %s %s %s", entry.Term, entry.Category, entry.Summary, entry.Example)
		assert.NotRegexp(t, oneIn, text, "glossary entry %s still shows x-in-y chance copy", entry.Slug)
	}
}
