package web

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"strings"
)

// pageFiles maps a page name to the template file that defines its content.
// The shell and the auth screens share the layout, so they share this map.
var pageFiles = map[string]string{
	"home":           "templates/home.html",
	"live":           "templates/live.html",
	"week":           "templates/week.html",
	"slip":           "templates/slip.html",
	"slip-manage":    "templates/slip_manage.html",
	"share":          "templates/share.html",
	"pick":           "templates/pick.html",
	"pickem":         "templates/pickem.html",
	"player":         "templates/player.html",
	"research":       "templates/research.html",
	"research-bet":   "templates/research_bet.html",
	"record":         "templates/record.html",
	"record-member":  "templates/record_member.html",
	"recap":          "templates/recap.html",
	"login":          "templates/login.html",
	"dev-login":      "templates/dev-login.html",
	"join":           "templates/join.html",
	"groups":         "templates/groups.html",
	"profile":        "templates/profile.html",
	"bankroll":       "templates/bankroll.html",
	"sandbox":        "templates/sandbox.html",
	"analyzer-guide": "templates/analyzer_guide.html",
	"docs":           "templates/docs.html",
	"market-eval":    "templates/market_eval.html",
}

// partialsFile holds the fragments HTMX swaps into a page. Each fragment is a
// named template in the file.
const partialsFile = "templates/partials.html"

// recordPartsFile holds the Record Book fragments and their shared sections.
const recordPartsFile = "templates/record_parts.html"

// recordGroupFile holds the group Record Book totals, standings, highlights, charts, and closed sections.
const recordGroupFile = "templates/record_group.html"

// recordProfileFile holds the member highlight cards and team tally sections.
const recordProfileFile = "templates/record_profile.html"

// partialFiles names the fragments the slip screen can render on its own.
var partialFiles = map[string]string{
	"record-group-graded":          recordPartsFile,
	"record-group-closest":         recordPartsFile,
	"record-member-graded":         recordPartsFile,
	"record-member-closest":        recordPartsFile,
	"record-report":                recordPartsFile,
	"record-history-coop":          recordPartsFile,
	"record-history-versus":        recordPartsFile,
	"record-history-pickem":        recordPartsFile,
	"record-member-history-coop":   recordPartsFile,
	"record-member-history-versus": recordPartsFile,
	"record-member-history-pickem": recordPartsFile,
	"group-list":                   partialsFile,
	"mode-emblem":                  partialsFile,
	"slip-create-games":            partialsFile,
	"slip-panel":                   partialsFile,
	"highlights-strip":             partialsFile,
	"slip-share-card":              partialsFile,
	"slip-export":                  partialsFile,
	"slip-activity":                partialsFile,
	"slip-wager":                   partialsFile,
	"leg-form":                     partialsFile,
	"leg-added":                    partialsFile,
	"game-props":                   partialsFile,
	"pick-boost-bar":               partialsFile,
	"pick-body":                    partialsFile,
	"pick-slate":                   partialsFile,
	"pick-detail":                  partialsFile,
	"pick-detail-empty":            partialsFile,
	"pick-line-group":              partialsFile,
	"price-chance":                 partialsFile,
	"pick-tray":                    partialsFile,
	"pick-dock":                    partialsFile,
	"pick-swap":                    partialsFile,
	"player-lines-body":            partialsFile,
	"player-line-group":            partialsFile,
	"search-suggestions":           partialsFile,
	"research-game":                partialsFile,
	"research-player":              partialsFile,
	"research-explore":             partialsFile,
	"research-bet-preview":         partialsFile,
	"research-leg-preview":         partialsFile,
	"build-workbench":              partialsFile,
	"term-tip":                     partialsFile,
	"bet-add-sheet":                partialsFile,
	"header-bankroll-link":         partialsFile,
	"bankroll-content":             "templates/bankroll.html",
	"bug-report-success":           partialsFile,
	"bug-report-error":             partialsFile,
	"sandbox-drawer":               partialsFile,
	"live-panel":                   partialsFile,
	"notification-switch":          partialsFile,
	"pickem-card-swap":             "templates/pickem.html",
}

// Renderer parses and runs the page templates. It is safe to use from several
// requests at once.
type Renderer struct {
	fsys   fs.FS
	reload bool
	pages  map[string]*template.Template
}

// NewRenderer loads the layout and every page from fsys. With reload set it
// reads the templates again on each Render, so a dev edit shows up on the next
// request. Either way it parses once up front, so a broken template fails at
// startup.
func NewRenderer(fsys fs.FS, reload bool) (*Renderer, error) {
	renderer := &Renderer{
		fsys:   fsys,
		reload: reload,
		pages:  make(map[string]*template.Template, len(pageFiles)),
	}

	for name, file := range pageFiles {
		tmpl, err := renderer.parse(file)
		if err != nil {
			return nil, err
		}
		if !reload {
			renderer.pages[name] = tmpl
		}
	}

	return renderer, nil
}

// Render returns the page's full HTML for data, which must satisfy the layout's
// fields. It buffers, so a failed render writes nothing.
func (r *Renderer) Render(name string, data any) ([]byte, error) {
	tmpl, err := r.template(name)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "layout", data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}

	return out.Bytes(), nil
}

// RenderPartial returns one HTMX fragment for data. It buffers, so a failed
// render writes nothing.
func (r *Renderer) RenderPartial(name string, data any) ([]byte, error) {
	file, ok := partialFiles[name]
	if !ok {
		return nil, fmt.Errorf("unknown partial %q", name)
	}

	files := []string{"templates/avatar.html", "templates/media.html"}
	switch file {
	case recordPartsFile, recordProfileFile:
		files = append(files, partialsFile, recordPartsFile, recordProfileFile, recordGroupFile)
	case partialsFile:
		files = append(files, file)
	default:
		files = append(files, partialsFile, file)
	}
	tmpl, err := parseFiles(r.fsys, files...)
	if err != nil {
		return nil, fmt.Errorf("parse partial %s: %w", name, err)
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, name, data); err != nil {
		return nil, fmt.Errorf("render partial %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// template returns the parsed page, reloading it from the file system in dev.
func (r *Renderer) template(name string) (*template.Template, error) {
	file, ok := pageFiles[name]
	if !ok {
		return nil, fmt.Errorf("unknown page %q", name)
	}
	if !r.reload {
		return r.pages[name], nil
	}

	return r.parse(file)
}

// templateFuncs are the helpers every template set shares.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"asset":          AssetURL,
		"dict":           templateDict,
		"list":           func(values ...string) []string { return values },
		"inc":            func(value int) int { return value + 1 },
		"resultClass":    resultClass,
		"resultLabel":    resultLabel,
		"parseSplitLine": parseSplitLine,
		"pickRowKey":     pickRowKey,
		"withoutChance":  func(v PriceChanceView) PriceChanceView { return v.withoutChance() },
		"termTip":        termTip,
	}
}

// pickRowKey renders the stable client key for one pick row. Keys must stay
// stable across a swap for the same selection, because the client's change
// flash only fires when a key that already existed renders different text.
// Adding a field to this identity means every row view changes with it.
func pickRowKey(row any) string {
	switch v := row.(type) {
	case PickRowView:
		return pickRowKeyParts(v.GameID, v.Market, v.Team, v.PlayerName, v.Side)
	case LegHighlightView:
		return pickRowKeyParts(v.GameID, v.Market, v.Team, v.PlayerName, v.Side)
	}
	return ""
}

func pickRowKeyParts(gameID, market, team, player, side string) string {
	return fmt.Sprintf("pick:%s:%s:%s:%s:%s", gameID, market, team, player, side)
}

// SplitLineParts holds a parsed split-line badge broken into an optional prefix
// (such as "Spread") and ordered per-book quotes for rendering FD/DK logos.
type SplitLineParts struct {
	Raw    string
	Prefix string
	Items  []SplitLineItem
}

// SplitLineItem is one book's portion of a split-line comparison.
type SplitLineItem struct {
	Book  string // "draftkings" or "fanduel"
	Code  string // "DK" or "FD"
	Value string // e.g. "200.5 (-114)"
}

// parseSplitLine splits a formatted split-line string (e.g.
// "FD 200.5 (-114) · DK 197.5 (-113)" or "Spread: DK -3.5 · FD -3") into
// structured items so templates can render official book logos.
func parseSplitLine(raw string) SplitLineParts {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return SplitLineParts{}
	}
	parts := SplitLineParts{Raw: raw}
	body := raw
	if prefix, rest, ok := strings.Cut(raw, ": "); ok {
		parts.Prefix = strings.TrimSpace(prefix)
		body = strings.TrimSpace(rest)
	}
	for chunk := range strings.SplitSeq(body, "·") {
		chunk = strings.TrimSpace(chunk)
		switch {
		case strings.HasPrefix(chunk, "FD "):
			parts.Items = append(parts.Items, SplitLineItem{
				Book:  "fanduel",
				Code:  "FD",
				Value: strings.TrimSpace(strings.TrimPrefix(chunk, "FD ")),
			})
		case strings.HasPrefix(chunk, "DK "):
			parts.Items = append(parts.Items, SplitLineItem{
				Book:  "draftkings",
				Code:  "DK",
				Value: strings.TrimSpace(strings.TrimPrefix(chunk, "DK ")),
			})
		}
	}
	return parts
}

// templateDict builds a map from alternating key/value pairs for template calls.
func templateDict(values ...any) (map[string]any, error) {
	if len(values)%2 != 0 {
		return nil, errors.New("dict requires an even number of arguments")
	}
	out := make(map[string]any, len(values)/2)
	for i := 0; i < len(values); i += 2 {
		key, ok := values[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict key %d must be a string, got %T", i, values[i])
		}
		out[key] = values[i+1]
	}
	return out, nil
}

// parse builds one template set from the layout and a page.
func (r *Renderer) parse(file string) (*template.Template, error) {
	files := []string{
		"templates/layout.html",
		"templates/avatar.html",
		"templates/media.html",
		partialsFile,
	}
	if file == "templates/record.html" || file == "templates/record_member.html" {
		files = append(files, recordPartsFile, recordProfileFile, recordGroupFile)
	}
	files = append(files, file)
	tmpl, err := parseFiles(r.fsys, files...)
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	return tmpl, nil
}

// parseFiles reads each template file from fsys, strips leading indentation
// after newlines, and parses it under its base name like ParseFS.
func parseFiles(fsys fs.FS, files ...string) (*template.Template, error) {
	tmpl := template.New("root").Funcs(templateFuncs())
	for _, file := range files {
		raw, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		if _, err := tmpl.New(path.Base(file)).Parse(stripTemplateIndent(raw)); err != nil {
			return nil, err
		}
	}
	return tmpl, nil
}

// stripTemplateIndent replaces a newline followed by spaces or tabs with the
// newline alone so rendered HTML is smaller while template error line numbers
// and inline spacing stay intact.
func stripTemplateIndent(src []byte) string {
	var out strings.Builder
	out.Grow(len(src))
	atLineStart := false
	for _, b := range src {
		if atLineStart && (b == ' ' || b == '\t') {
			continue
		}
		atLineStart = b == '\n'
		out.WriteByte(b)
	}
	return out.String()
}
