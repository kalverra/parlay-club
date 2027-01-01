package web_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

type countingFS struct {
	fsys  fs.FS
	opens atomic.Int64
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens.Add(1)
	return c.fsys.Open(name)
}

func TestRendererReloadsFromDisk(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "first")

	renderer, err := webui.NewRenderer(os.DirFS(dir), true)
	require.NoError(t, err)

	page := webui.Page{Title: "Slip", Tab: webui.TabWeek}

	first, err := renderer.Render("slip", page)
	require.NoError(t, err)
	assert.Contains(t, string(first), "first")

	writeTemplate(t, dir, "slip.html", `{{define "content"}}second{{end}}`)

	second, err := renderer.Render("slip", page)
	require.NoError(t, err)
	assert.Contains(t, string(second), "second")
}

func TestRendererCachesWhenNotReloading(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "first")

	renderer, err := webui.NewRenderer(os.DirFS(dir), false)
	require.NoError(t, err)

	writeTemplate(t, dir, "slip.html", `{{define "content"}}second{{end}}`)

	out, err := renderer.Render("slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	require.NoError(t, err)
	assert.Contains(t, string(out), "first")
	assert.NotContains(t, string(out), "second")
}

func TestRendererRejectsBrokenTemplates(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "first")
	writeTemplate(t, dir, "layout.html", `{{define "layout"}}{{template "content" .}}`)

	_, err := webui.NewRenderer(os.DirFS(dir), false)
	require.Error(t, err)
}

func TestRendererRejectsUnknownPage(t *testing.T) {
	t.Parallel()

	renderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	_, err = renderer.Render("nope", webui.Page{})
	require.Error(t, err)
}

func TestRendererStripsIndentationPreservingLinesAndData(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "")
	writeTemplate(
		t,
		dir,
		"slip.html",
		"{{define \"content\"}}\n    <div>\n\t  <span>hello world</span>\n  <p>{{.Title}}</p>\n    </div>\n{{end}}",
	)
	writeTemplate(t, dir, "partials_pick.html", "{{define \"pick-slate\"}}\n    <span>\n      ok\n    </span>\n{{end}}")

	renderer, err := webui.NewRenderer(os.DirFS(dir), false)
	require.NoError(t, err)

	full, err := renderer.Render("slip", webui.Page{Title: "  keep\n  spaces", Tab: webui.TabWeek})
	require.NoError(t, err)
	assert.Contains(
		t,
		string(full),
		"<main>\n<div>\n<span>hello world</span>\n<p>  keep\n  spaces</p>\n</div>\n</main>",
	)

	partial, err := renderer.RenderPartial("pick-slate", struct{}{})
	require.NoError(t, err)
	assert.Equal(t, "\n<span>\nok\n</span>\n", string(partial))
}

func TestRendererKeepsTemplateErrorLineNumbers(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "ok")
	writeTemplate(t, dir, "slip.html", "{{define \"content\"}}\n    <div>\n      {{.Missing}}\n    </div>\n{{end}}")

	renderer, err := webui.NewRenderer(os.DirFS(dir), false)
	require.NoError(t, err)

	_, err = renderer.Render("slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "slip.html:3:")
}

func TestMediaHelpersRenderAndFallback(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "")
	mediaBytes, err := assets.Templates.ReadFile("templates/media.html")
	require.NoError(t, err)
	writeTemplate(t, dir, "media.html", string(mediaBytes))
	writeTemplate(t, dir, "partials_pick.html", `
		{{define "pick-slate"}}
			<div id="logo-with-url">{{template "team-logo" (dict "URL" "https://a.espncdn.com/buf.png")}}</div>
			<div id="logo-with-fallback">{{template "team-logo" (dict "URL" "" "Fallback" "BUF" "Size" "h-6 w-6")}}</div>
			<div id="logo-empty">{{template "team-logo" (dict "URL" "")}}</div>
			<div id="portrait-with-url">{{template "player-portrait" (dict "URL" "https://a.espncdn.com/ja.png" "Initials" "JA")}}</div>
			<div id="portrait-empty">{{template "player-portrait" (dict "URL" "" "Initials" "JA")}}</div>
			<div id="matchup">{{template "matchup-logos" (dict "AwayURL" "https://a.espncdn.com/buf.png" "HomeURL" "https://a.espncdn.com/kc.png")}}</div>
		{{end}}
	`)
	writeTemplate(t, dir, "slip.html", `{{define "content"}}{{template "pick-slate" .}}{{end}}`)

	renderer, err := webui.NewRenderer(os.DirFS(dir), false)
	require.NoError(t, err)

	full, err := renderer.Render("slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	require.NoError(t, err)

	partial, err := renderer.RenderPartial("pick-slate", struct{}{})
	require.NoError(t, err)

	for _, html := range []string{string(full), string(partial)} {
		assert.Contains(t, html, `src="https://a.espncdn.com/buf.png"`)
		assert.Contains(t, html, `data-fallback-img`)
		assert.Contains(t, html, `referrerpolicy="no-referrer"`)
		assert.Contains(t, html, `loading="lazy"`)
		assert.Contains(t, html, `data-fallback-badge`)
		assert.Contains(t, html, `>BUF</span>`)
		assert.Contains(t, html, `>JA</span>`)
		assert.Contains(t, html, `src="https://a.espncdn.com/kc.png"`)
		assert.Contains(t, html, `<div id="logo-empty"></div>`)
	}
}

func TestRendererCachesPartialsWhenNotReloading(t *testing.T) {
	t.Parallel()

	cfs := &countingFS{fsys: assets.Templates}
	renderer, err := webui.NewRenderer(cfs, false)
	require.NoError(t, err)

	opensAfterNew := cfs.opens.Load()
	assert.Positive(t, opensAfterNew, "NewRenderer should parse templates up front")

	cases := []struct {
		name string
		data any
		want string
	}{
		{name: "pick-detail-empty", data: nil, want: `id="pick-detail"`},
		{
			name: "notification-switch",
			data: map[string]any{
				"Kind":    "reminder",
				"Label":   "Reminders",
				"Help":    "Ping before kickoff.",
				"Enabled": true,
			},
			want: `data-notification-switch="reminder"`,
		},
		{name: "term-tip", data: map[string]any{"Label": "EV", "Href": ""}, want: "<span>EV</span>"},
		{
			name: "sandbox-phone",
			data: map[string]any{"Target": "/pick", "ShowControls": false},
			want: `data-phone-path`,
		},
	}

	for _, tc := range cases {
		for range 2 {
			out, err := renderer.RenderPartial(tc.name, tc.data)
			require.NoError(t, err, "partial %s", tc.name)
			assert.Contains(t, string(out), tc.want)
		}
	}

	assert.Equal(t, opensAfterNew, cfs.opens.Load(), "RenderPartial must not reopen templates when reload is false")
}

func TestRendererReloadsPartialsFromDisk(t *testing.T) {
	t.Parallel()

	dir := writeTemplates(t, "ok")
	writeTemplate(t, dir, "partials_pick.html", `{{define "pick-slate"}}first{{end}}`)

	cfs := &countingFS{fsys: os.DirFS(dir)}
	renderer, err := webui.NewRenderer(cfs, true)
	require.NoError(t, err)

	opensAfterNew := cfs.opens.Load()

	first, err := renderer.RenderPartial("pick-slate", struct{}{})
	require.NoError(t, err)
	assert.Equal(t, "first", string(first))
	assert.Greater(t, cfs.opens.Load(), opensAfterNew)

	opensAfterFirst := cfs.opens.Load()
	writeTemplate(t, dir, "partials_pick.html", `{{define "pick-slate"}}second{{end}}`)

	second, err := renderer.RenderPartial("pick-slate", struct{}{})
	require.NoError(t, err)
	assert.Equal(t, "second", string(second))
	assert.Greater(t, cfs.opens.Load(), opensAfterFirst)
}

func TestRendererConcurrentRenderPartial(t *testing.T) {
	t.Parallel()

	renderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	const workers = 16
	const iterations = 10
	var wg sync.WaitGroup
	errCh := make(chan error, workers*iterations*3)

	for range workers {
		wg.Go(func() {
			for range iterations {
				if _, err := renderer.RenderPartial("pick-detail-empty", nil); err != nil {
					errCh <- err
				}
				if _, err := renderer.RenderPartial("term-tip", map[string]any{"Label": "EV", "Href": ""}); err != nil {
					errCh <- err
				}
				phoneData := map[string]any{"Target": "/pick", "ShowControls": false}
				if _, err := renderer.RenderPartial("sandbox-phone", phoneData); err != nil {
					errCh <- err
				}
			}
		})
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestRendererRejectsUnknownPartial(t *testing.T) {
	t.Parallel()

	renderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	_, err = renderer.RenderPartial("nope", nil)
	require.Error(t, err)
}

func TestRendererRejectsBrokenPartialTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		body string
	}{
		{
			name: "broken partials_pick.html",
			file: "partials_pick.html",
			body: `{{define "pick-slate"}}{{if true}}unclosed`,
		},
		{
			name: "broken partials_shared.html",
			file: "partials_shared.html",
			body: `{{define "price-chance"}}{{if true}}unclosed`,
		},
		{
			name: "broken sandbox_phone.html",
			file: "sandbox_phone.html",
			body: `{{define "sandbox-phone"}}{{if true}}unclosed`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := writeTemplates(t, "ok")
			writeTemplate(t, dir, tc.file, tc.body)

			_, err := webui.NewRenderer(os.DirFS(dir), false)
			require.Error(t, err)
		})
	}
}

func BenchmarkRenderPartial(b *testing.B) {
	renderer, err := webui.NewRenderer(assets.Templates, false)
	if err != nil {
		b.Fatalf("NewRenderer: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := renderer.RenderPartial("pick-detail-empty", nil); err != nil {
			b.Fatalf("RenderPartial: %v", err)
		}
	}
}

// writeTemplates writes a minimal template set and returns its directory.
func writeTemplates(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()

	writeTemplate(t, dir, "layout.html", `{{define "layout"}}<main>{{template "content" .}}</main>{{end}}`)
	writeTemplate(t, dir, "avatar.html", `{{define "avatar"}}{{end}}`)
	writeTemplate(
		t,
		dir,
		"media.html",
		`{{define "team-logo"}}{{end}}{{define "player-portrait"}}{{end}}{{define "matchup-logos"}}{{end}}`+
			`{{define "leg-visual"}}{{end}}`,
	)
	for _, name := range []string{
		"partials_shared.html",
		"partials_slip.html",
		"partials_pick.html",
		"partials_highlights.html",
		"partials_research.html",
		"partials_live.html",
		"partials_share.html",
	} {
		writeTemplate(t, dir, name, "")
	}
	writeTemplate(t, dir, "term_tip.html", "")
	writeTemplate(t, dir, "record_parts.html", "")
	writeTemplate(t, dir, "record_group.html", "")
	writeTemplate(t, dir, "record_profile.html", "")
	writeTemplate(t, dir, "sandbox_phone.html", "")
	pages := []string{
		"home",
		"live",
		"week",
		"slip",
		"slip_manage",
		"share",
		"pick",
		"signals",
		"pickem",
		"player",
		"research_bet",
		"research_game",
		"research_player",
		"record",
		"record_member",
		"recap",
		"login",
		"dev-login",
		"join",
		"groups",
		"profile",
		"bankroll",
		"sandbox",
		"analyzer_guide",
		"analyzer_results",
		"docs",
		"market_eval",
	}
	for _, page := range pages {
		writeTemplate(t, dir, page+".html", `{{define "content"}}`+content+`{{end}}`)
	}

	return dir
}

func writeTemplate(t *testing.T, dir, name, content string) {
	t.Helper()

	file := filepath.Join(dir, "templates", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
}
