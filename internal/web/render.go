package web

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// pageFiles maps a page name to the template file that defines its content.
// The shell and the auth screens share the layout, so they share this map.
var pageFiles = map[string]string{
	"home":                 "templates/home.html",
	"live":                 "templates/live.html",
	"week":                 "templates/week.html",
	"slip":                 "templates/slip.html",
	"slip-manage":          "templates/slip_manage.html",
	"share":                "templates/share.html",
	"pick":                 "templates/pick.html",
	"signals":              "templates/signals.html",
	"pickem":               "templates/pickem.html",
	"player":               "templates/player.html",
	"research-bet":         "templates/research_bet.html",
	"research-game-page":   "templates/research_game.html",
	"research-player-page": "templates/research_player.html",
	"record":               "templates/record.html",
	"record-member":        "templates/record_member.html",
	"recap":                "templates/recap.html",
	"login":                "templates/login.html",
	"dev-login":            "templates/dev-login.html",
	"join":                 "templates/join.html",
	"groups":               "templates/groups.html",
	"profile":              "templates/profile.html",
	"bankroll":             "templates/bankroll.html",
	"sandbox":              "templates/sandbox.html",
	"analyzer-guide":       "templates/analyzer_guide.html",
	"docs":                 "templates/docs.html",
	"market-eval":          "templates/market_eval.html",
}

// Domain-split partial files hold the fragments HTMX swaps into a page.
const (
	partialsSharedFile     = "templates/partials_shared.html"
	partialsSlipFile       = "templates/partials_slip.html"
	partialsPickFile       = "templates/partials_pick.html"
	partialsHighlightsFile = "templates/partials_highlights.html"
	partialsResearchFile   = "templates/partials_research.html"
	partialsLiveFile       = "templates/partials_live.html"
	partialsShareFile      = "templates/partials_share.html"
)

// sharedPartialFiles are loaded together so cross-partial {{template}} calls
// work everywhere without manual dependency lists.
var sharedPartialFiles = []string{
	partialsSharedFile,
	partialsSlipFile,
	partialsPickFile,
	partialsHighlightsFile,
	partialsResearchFile,
	partialsLiveFile,
	partialsShareFile,
}

func isSharedPartialFile(file string) bool {
	return slices.Contains(sharedPartialFiles, file)
}

// partialCacheKey collapses all domain-split partial files to one shared
// compiled template set so NewRenderer parses them once instead of seven times.
func partialCacheKey(file string) string {
	if isSharedPartialFile(file) {
		return partialsSharedFile
	}
	return file
}

// termTipFile holds the shared term-tip card template so both the page
// templates and the server-side annotator render one markup source.
const termTipFile = "templates/term_tip.html"

// recordPartsFile holds the Record Book fragments and their shared sections.
const recordPartsFile = "templates/record_parts.html"

// recordGroupFile holds the group Record Book totals, standings, highlights, charts, and closed sections.
const recordGroupFile = "templates/record_group.html"

// recordProfileFile holds the member highlight cards and team tally sections.
const recordProfileFile = "templates/record_profile.html"

// partialFiles names the fragments the slip screen can render on its own.
var partialFiles = map[string]string{
	"record-group-graded":           recordPartsFile,
	"record-group-closest":          recordPartsFile,
	"record-member-graded":          recordPartsFile,
	"record-member-closest":         recordPartsFile,
	"record-report":                 recordPartsFile,
	"record-history-coop":           recordPartsFile,
	"record-history-versus":         recordPartsFile,
	"record-history-pickem":         recordPartsFile,
	"record-member-history-coop":    recordPartsFile,
	"record-member-history-versus":  recordPartsFile,
	"record-member-history-pickem":  recordPartsFile,
	"group-list":                    partialsSharedFile,
	"mode-emblem":                   partialsSharedFile,
	"leg-outcome-mark":              partialsSharedFile,
	"slip-create-games":             partialsSlipFile,
	"slip-panel":                    partialsSlipFile,
	"highlights-strip":              partialsHighlightsFile,
	"slip-share-card":               partialsShareFile,
	"slip-export":                   partialsSlipFile,
	"slip-activity":                 partialsSlipFile,
	"slip-wager":                    partialsSlipFile,
	"leg-form":                      partialsSlipFile,
	"leg-value-pill":                partialsSharedFile,
	"leg-live-review-pills":         partialsSharedFile,
	"leg-review-pills":              partialsSharedFile,
	"ticket-check":                  partialsSharedFile,
	"slip-review-tags":              partialsSharedFile,
	"slip-pairs":                    partialsSharedFile,
	"leg-reasoning":                 partialsSlipFile,
	"leg-added":                     partialsSlipFile,
	"game-props":                    partialsResearchFile,
	"pick-boost-bar":                partialsPickFile,
	"pick-tray-boost-trigger":       partialsPickFile,
	"pick-boost-dialog":             partialsPickFile,
	"pick-body":                     partialsPickFile,
	"pick-slate":                    partialsPickFile,
	"pick-detail":                   partialsPickFile,
	"pick-detail-empty":             partialsPickFile,
	"signals-body":                  "templates/signals.html",
	"signal-row":                    "templates/signals.html",
	"leg-visual":                    partialsSharedFile,
	"team-logo":                     partialsSharedFile,
	"pick-line-group":               partialsPickFile,
	"price-chance":                  partialsSharedFile,
	"chance-explain":                partialsSharedFile,
	"hit-chance-pill-explain":       partialsSharedFile,
	"line-movement":                 partialsSharedFile,
	"pick-tray":                     partialsPickFile,
	"pick-dock":                     partialsPickFile,
	"featured-shelf":                partialsHighlightsFile,
	"pick-swap":                     partialsPickFile,
	"player-lines-body":             partialsPickFile,
	"player-line-group":             partialsPickFile,
	"universal-search-results":      partialsSharedFile,
	"research-game":                 partialsResearchFile,
	"research-player":               partialsResearchFile,
	"research-bet-preview":          partialsResearchFile,
	"research-leg-preview":          partialsResearchFile,
	"research-preview-player-chart": partialsResearchFile,
	"research-preview-epa-matchup":  partialsResearchFile,
	"research-preview-pricing":      partialsResearchFile,
	"term-tip":                      termTipFile,
	"bet-add-sheet":                 partialsPickFile,
	"header-bankroll-link":          partialsSharedFile,
	"bankroll-content":              "templates/bankroll.html",
	"sandbox-drawer":                partialsSharedFile,
	"sandbox-phone":                 "templates/sandbox_phone.html",
	"live-board":                    partialsLiveFile,
	"live-panel":                    partialsLiveFile,
	"notification-switch":           partialsSharedFile,
	"pickem-card-swap":              "templates/pickem.html",
}

// Renderer parses and runs the page templates. It is safe to use from several
// requests at once.
type Renderer struct {
	fsys     fs.FS
	reload   bool
	pages    map[string]*template.Template
	partials map[string]*template.Template
}

// NewRenderer loads the layout, every page, and every partial file set from
// fsys. With reload set it reads the templates again on each Render, so a dev
// edit shows up on the next request. Either way it parses once up front, so a
// broken template fails at startup.
func NewRenderer(fsys fs.FS, reload bool) (*Renderer, error) {
	renderer := &Renderer{
		fsys:     fsys,
		reload:   reload,
		pages:    make(map[string]*template.Template, len(pageFiles)),
		partials: make(map[string]*template.Template),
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

	seenPartials := make(map[string]bool)
	for _, file := range partialFiles {
		key := partialCacheKey(file)
		if seenPartials[key] {
			continue
		}
		seenPartials[key] = true
		tmpl, err := parseFiles(fsys, partialFileSet(key)...)
		if err != nil {
			return nil, fmt.Errorf("parse partial templates %s: %w", key, err)
		}
		if !reload {
			renderer.partials[key] = tmpl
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

	key := partialCacheKey(file)
	tmpl := r.partials[key]
	if r.reload {
		var err error
		tmpl, err = parseFiles(r.fsys, partialFileSet(key)...)
		if err != nil {
			return nil, fmt.Errorf("parse partial %s: %w", name, err)
		}
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, name, data); err != nil {
		return nil, fmt.Errorf("render partial %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// partialFileSet returns the template files needed to parse partials in file.
func partialFileSet(file string) []string {
	files := []string{"templates/avatar.html", "templates/media.html"}
	switch {
	case file == recordPartsFile || file == recordProfileFile:
		files = append(files, sharedPartialFiles...)
		files = append(files, recordPartsFile, recordProfileFile, recordGroupFile)
	case file == termTipFile:
		files = append(files, termTipFile)
	case isSharedPartialFile(file):
		files = append(files, sharedPartialFiles...)
		files = append(files, termTipFile)
	default:
		files = append(files, sharedPartialFiles...)
		files = append(files, termTipFile, file)
	}
	return files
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
		"asset":                   AssetURL,
		"dict":                    templateDict,
		"list":                    func(values ...string) []string { return values },
		"inc":                     func(value int) int { return value + 1 },
		"resultClass":             resultClass,
		"resultLabel":             resultLabel,
		"trimSidePrefix":          trimSidePrefix,
		"pickRowKey":              pickRowKey,
		"withoutChance":           func(v PriceChanceView) PriceChanceView { return v.withoutChance() },
		"explainChance":           func(v PriceChanceView, kind, from string) PriceChanceView { return v.withChanceExplain(kind, from) },
		"explainHitChance":        explainHitChance,
		"explainHitChanceReceipt": explainHitChanceReceipt,
		"termTip":                 termTip,
		"termTipContext":          termTipContext,
		"annotateTerms":           annotateTerms,
		"annotateTermsDrill":      annotateTermsDrill,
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

// trimSidePrefix strips a redundant "Over " / "Under " word from a leg's
// displayed selection when the matching O/U side badge is already shown.
// Partial-word matches (like "Over-time") and mismatched sides are left alone.
func trimSidePrefix(side, selection string) string {
	var words []string
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "OVER":
		words = []string{"Over", "OVER", "over"}
	case "UNDER":
		words = []string{"Under", "UNDER", "under"}
	default:
		return selection
	}
	trimmed := strings.TrimSpace(selection)
	for _, word := range words {
		if after, ok := strings.CutPrefix(trimmed, word+" "); ok && strings.TrimSpace(after) != "" {
			return strings.TrimSpace(after)
		}
		if strings.Contains(trimmed, " "+word+" ") {
			return strings.Replace(trimmed, " "+word+" ", " ", 1)
		}
	}
	return selection
}

// SplitLineParts holds a split-line badge broken into an optional prefix
// (such as "BUF" or "O/U") and ordered per-book quotes for rendering FD/DK
// logos with each book's price and implied chance. Alternate is the one book
// the surrounding row does not already show, so a pick row can draw just that.
type SplitLineParts struct {
	Raw       string
	Prefix    string
	Items     []SplitLineItem
	Alternate *SplitLineItem
	From      string
}

// SplitLineItem is one book's portion of a split-line comparison.
type SplitLineItem struct {
	Book           string // "draftkings" or "fanduel"
	Code           string // "DK" or "FD"
	Line           string // e.g. "200.5" or "-3.5"; may be empty
	PriceChance    PriceChanceView
	RowPriceChance PriceChanceView // price-only badge for the compact prop row echo
	Review         LegReviewView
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
	}
	files = append(files, sharedPartialFiles...)
	files = append(files, termTipFile)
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
