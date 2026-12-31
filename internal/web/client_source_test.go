package web_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// clientSource returns every browser client TypeScript source in a stable
// order. Source-string tests read this instead of the generated bundle so
// they stay independent of the bundler's formatting.
func clientSource(t *testing.T) string {
	t.Helper()

	root := filepath.Join("..", "..", "web", "client")
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".test.ts") {
			return nil
		}
		files = append(files, path)
		return nil
	})
	require.NoError(t, err)
	sort.Strings(files)

	var source strings.Builder
	for _, file := range files {
		//nolint:gosec // files come from the local web/client source tree.
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		source.Write(data)
		source.WriteString("\n")
	}
	require.NotEmpty(t, source.String())
	return source.String()
}
