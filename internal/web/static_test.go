package web_test

import (
	"bytes"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

func TestAssetURL(t *testing.T) {
	t.Parallel()

	url := webui.AssetURL("app.css")
	assert.Regexp(t, `^/static/app\.css\?v=[0-9a-f]{10}$`, url)
	assert.NotEqual(t, url, webui.AssetURL("app.js"))
	assert.Equal(t, "/static/missing.css", webui.AssetURL("missing.css"))
}

func TestStaticHandlerServesForAYear(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/app.css", nil))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", recorder.Header().Get("Cache-Control"))
	assert.Equal(t, "text/css; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.NotEmpty(t, recorder.Body.String())
}

func TestStaticHandlerIgnoresVersionQuery(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		webui.AssetURL("app.js"),
		nil,
	))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "text/javascript; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.NotEmpty(t, recorder.Body.String())
}

func TestStaticHandlerMissingFile(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/missing.css", nil))

	assert.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestStaticHasTheInstallIcons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		size int
	}{
		{name: "icon-180.png", size: 180},
		{name: "icon-192.png", size: 192},
		{name: "icon-512.png", size: 512},
		{name: "icon-maskable-512.png", size: 512},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source, err := fs.ReadFile(assets.Static, "static/"+test.name)
			require.NoError(t, err)

			icon, err := png.Decode(bytes.NewReader(source))
			require.NoError(t, err)

			bounds := icon.Bounds()
			assert.Equal(t, test.size, bounds.Dx())
			assert.Equal(t, test.size, bounds.Dy())
		})
	}
}

func TestStaticHandlerStaysInsideStaticDir(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	for _, path := range []string{"/static/../go.mod", "/static/..%2Fgo.mod", "/static/../../etc/passwd"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		assert.NotEqual(t, http.StatusOK, recorder.Code, "path %s escaped the static dir", path)
	}
}

func TestStaticHostsFontsUnder100KB(t *testing.T) {
	t.Parallel()

	fontFiles := []string{
		"barlow-condensed-v13-latin-600.woff2",
		"barlow-condensed-v13-latin-700.woff2",
		"ibm-plex-mono-v23-latin-400.woff2",
		"ibm-plex-mono-v23-latin-500.woff2",
		"ibm-plex-mono-v23-latin-600.woff2",
		"space-grotesk-v22-latin-500-700.woff2",
	}
	licenses := []string{
		"barlow-condensed-OFL.txt",
		"ibm-plex-mono-OFL.txt",
		"space-grotesk-OFL.txt",
	}

	handler := webui.StaticHandler()
	var total int
	for _, name := range fontFiles {
		data, err := fs.ReadFile(assets.Static, "static/"+name)
		require.NoError(t, err)
		require.True(t, bytes.HasPrefix(data, []byte("wOF2")), "%s is not a valid woff2 file", name)
		total += len(data)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/"+name, nil))
		assert.Equal(t, http.StatusOK, rec.Code, name)
		assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"), name)
	}
	assert.Less(t, total, 100*1024, "total font size must stay under 100 KB")

	for _, name := range licenses {
		data, err := fs.ReadFile(assets.Static, "static/"+name)
		require.NoError(t, err)
		assert.NotEmpty(t, data, name)
	}
}
