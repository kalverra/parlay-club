package web

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

var (
	templateTagRE  = regexp.MustCompile(`(?s)<([a-zA-Z][a-zA-Z0-9:-]*)((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	dataTrackRE    = regexp.MustCompile(`\bdata-track\s*=\s*"([^"]*)"`)
	mutationAttrRE = regexp.MustCompile(`\bhx-(?:post|put|delete|patch)\b`)
	autoSubmitRE   = regexp.MustCompile(`\bonchange\s*=\s*"[^"]*requestSubmit[^"]*"`)
	trackNameRE    = regexp.MustCompile(`^[a-z]+(?:-[a-z]+)*$`)
)

// TestEngagementTrackNamesAreValid keeps the Go allowlist and the browser's
// name pattern in line.
func TestEngagementTrackNamesAreValid(t *testing.T) {
	t.Parallel()

	for name := range engagementTapNames {
		assert.Regexp(t, trackNameRE, name)
	}
}

// TestTemplatesMarkEveryButtonAndSavingControl scans the templates instead of
// keeping a second list. A new button or a control that saves data fails until
// it carries a data-track name the server accepts.
func TestTemplatesMarkEveryButtonAndSavingControl(t *testing.T) {
	t.Parallel()

	checked := 0
	used := make(map[string]bool)
	err := fs.WalkDir(assets.Templates, "templates", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}

		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		source := string(data)
		for _, match := range templateTagRE.FindAllStringSubmatchIndex(source, -1) {
			tag := strings.ToLower(source[match[2]:match[3]])
			attrs := source[match[4]:match[5]]
			line := strings.Count(source[:match[0]], "\n") + 1
			location := filepath.ToSlash(path) + ":" + strconv.Itoa(line)

			if track := dataTrackRE.FindStringSubmatch(attrs); track != nil {
				assert.NotEmpty(t, track[1], "%s has an empty data-track", location)
				assert.Truef(t, engagementTapNames[track[1]], "%s uses unknown data-track %q", location, track[1])
				used[track[1]] = true
			}

			needsTrack := tag == "button" ||
				(tag != "form" && (mutationAttrRE.MatchString(attrs) || autoSubmitRE.MatchString(attrs)))
			if !needsTrack {
				continue
			}
			checked++
			assert.NotNilf(t, dataTrackRE.FindStringSubmatch(attrs), "%s <%s> needs a data-track name", location, tag)
		}
		return nil
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, checked, 150, "the scan should see every button and saving control")
	for name := range engagementTapNames {
		assert.Truef(t, used[name], "allowlisted tap %q is not used by any template control", name)
	}
}
