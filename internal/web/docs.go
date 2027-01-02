package web

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

// DocsPage is the shell data for the Docs hub and the glossary. Exactly one of
// Hub or Glossary is set, so web/templates/docs.html can render either screen
// from one template file.
type DocsPage struct {
	Page
	BackURL  string
	Nav      []DocsNavView
	Hub      *DocsHubView
	Glossary *DocsGlossaryView
}

// DocsNavView is one entry in the docs section switcher. The switcher forwards
// the sanitized back link so a person can return to the screen they came from.
type DocsNavView struct {
	Label   string
	Href    string
	Current bool
}

// DocsHubView is the Docs overview: quick jumps, system explainers, and FAQ.
type DocsHubView struct {
	QuickJumps []DocsJumpView
	Sections   []DocsSectionView
	FAQ        []DocsFAQView
}

// DocsJumpView is one quick-jump card at the top of the hub.
type DocsJumpView struct {
	Label   string
	Href    string
	Summary string
}

// DocsSectionView is one "How systems work" section. Its ID is the stable
// anchor suffix: the section renders as id="sys-<ID>".
type DocsSectionView struct {
	ID      string
	Title   string
	Summary string
	Points  []string
	Links   []DocsLinkView
}

// DocsLinkView is one inline link under a section or FAQ answer.
type DocsLinkView struct {
	Label string
	Href  string
}

// DocsFAQView is one common question and its plain-language answer.
type DocsFAQView struct {
	Question  string
	Answer    string
	LinkLabel string
	LinkHref  string
}

// DocsGlossaryView is the searchable glossary. Entries is the filtered slice
// and Total is the unfiltered count.
type DocsGlossaryView struct {
	Query    string
	Entries  []GlossaryEntry
	Total    int
	Filtered bool
}

// GlossaryEntry is one user-facing betting or app term. Slug is the stable
// anchor suffix: the entry renders as id="term-<Slug>". Contexts holds optional
// named in-context lead notes keyed by where the term appears, and AutoLink
// lists curated unambiguous phrases the annotator may link in prose.
type GlossaryEntry struct {
	Slug     string
	Term     string
	Category string
	Summary  string
	Example  string
	Contexts map[string]string
	AutoLink []string
}

// TermTipLink is one extra action link rendered inside a term-tip card above
// the glossary link.
type TermTipLink struct {
	Label string
	Href  string
}

// TermTipView holds the data for the inline term-tip partial. It is built
// from glossaryEntries so pop-ups never drift from /docs/glossary. Summary and
// Example stay plain for search and existing callers; SummaryHTML and
// ExampleHTML carry drill-link annotations for the card body, ContextNote is
// the annotated in-context lead note when one applies, and Links holds optional
// extra links rendered above the glossary link.
type TermTipView struct {
	Slug        string
	Label       string
	Term        string
	Summary     string
	Example     string
	Href        string
	ContextNote template.HTML
	SummaryHTML template.HTML
	ExampleHTML template.HTML
	Links       []TermTipLink
}

// docsHandlers serves the docs hub, glossary, grading guide, market eval, and
// legacy results redirects.
type docsHandlers struct {
	baseHandlers
}

func (h *docsHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /docs", h.docsHub)
	mux.HandleFunc("GET /docs/glossary", h.docsGlossary)
	mux.HandleFunc("GET /docs/terms.json", h.docsTermsJSON)
	mux.HandleFunc("GET /docs/grading", h.analyzerGuide)
	mux.HandleFunc("GET /docs/market-eval", h.marketEval)
	mux.HandleFunc("GET /docs/evals", h.legacyResultsRedirect)
	mux.HandleFunc("GET /analyzer/guide", h.analyzerGuide)
	mux.HandleFunc("GET /analyzer/results", h.legacyResultsRedirect)
}

// docsHub serves GET /docs: plain-language explainers and common questions.
func (h *docsHandlers) docsHub(w http.ResponseWriter, r *http.Request) {
	backURL := safeReturnPath(r.URL.Query().Get("from"))
	page := h.pageWithTab(r, "Docs", TabDocs)
	page.Back = backOrDefault(r.URL.Query().Get("from"), "/")

	h.renderPage(w, "docs", DocsPage{
		Page:    page,
		BackURL: backURL,
		Nav:     docsNav("overview", backURL),
		Hub:     docsHubView(),
	})
}

// legacyResultsRedirect sends the retired Grading Results screens to the
// grading guide. It keeps a safe back link so the guide can return the person
// to the slip they came from.
func (h *docsHandlers) legacyResultsRedirect(w http.ResponseWriter, r *http.Request) {
	target := "/docs/grading"
	if backURL := safeReturnPath(r.URL.Query().Get("from")); backURL != "" {
		target += "?from=" + url.QueryEscape(backURL)
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
}

// docsGlossary serves GET /docs/glossary: the searchable term list. Filtering
// runs over the static slice, so it reads no database.
func (h *docsHandlers) docsGlossary(w http.ResponseWriter, r *http.Request) {
	backURL := safeReturnPath(r.URL.Query().Get("from"))
	query := strings.Join(strings.Fields(r.URL.Query().Get("q")), " ")
	entries := filterGlossary(glossaryEntries, query)
	page := h.pageWithTab(r, "Glossary", TabDocs)
	page.Back = backOrDefault(r.URL.Query().Get("from"), "/docs")

	h.renderPage(w, "docs", DocsPage{
		Page:    page,
		BackURL: backURL,
		Nav:     docsNav("glossary", backURL),
		Glossary: &DocsGlossaryView{
			Query:    query,
			Entries:  entries,
			Total:    len(glossaryEntries),
			Filtered: query != "",
		},
	})
}

// glossaryTermJSON is one entry in GET /docs/terms.json. The client fetches the
// map once and swaps these pre-annotated bodies into an open explainer card.
type glossaryTermJSON struct {
	Term        string            `json:"term"`
	SummaryHTML string            `json:"summaryHtml"`
	ExampleHTML string            `json:"exampleHtml"`
	Contexts    map[string]string `json:"contexts"`
	Href        string            `json:"href"`
}

// glossaryTermsJSON is the pre-encoded GET /docs/terms.json payload. It is
// built once from glossaryEntries, so the handler reads no database and runs no
// annotation per request.
var glossaryTermsJSON = buildGlossaryTermsJSON()

func buildGlossaryTermsJSON() []byte {
	terms := make(map[string]glossaryTermJSON, len(glossaryEntries))
	for _, entry := range glossaryEntries {
		tip := termTip(entry.Slug, "", "")
		contexts := make(map[string]string, len(entry.Contexts))
		for key, note := range entry.Contexts {
			contexts[key] = string(annotateTermsDrill(note, "", entry.Slug))
		}
		terms[entry.Slug] = glossaryTermJSON{
			Term:        entry.Term,
			SummaryHTML: string(tip.SummaryHTML),
			ExampleHTML: string(tip.ExampleHTML),
			Contexts:    contexts,
			Href:        tip.Href,
		}
	}
	body, err := json.Marshal(terms)
	if err != nil {
		panic("web: build glossary terms JSON: " + err.Error())
	}
	return body
}

// docsTermsJSON serves GET /docs/terms.json: the static pre-annotated term
// registry the drill-in explainer card fetches once. It reads no database.
func (h *docsHandlers) docsTermsJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(glossaryTermsJSON)
}

// docsNav builds the docs section switcher with the current section marked and
// the back link forwarded on every destination.
func docsNav(current, backURL string) []DocsNavView {
	suffix := ""
	if backURL != "" {
		suffix = "?from=" + url.QueryEscape(backURL)
	}

	return []DocsNavView{
		{Label: "Overview", Href: "/docs" + suffix, Current: current == "overview"},
		{Label: "Glossary", Href: "/docs/glossary" + suffix, Current: current == "glossary"},
		{Label: "Grading & Rules", Href: "/docs/grading" + suffix, Current: current == "grading"},
	}
}

// filterGlossary returns the entries whose term, category, summary, or example
// contains query, ignoring case. An empty query returns every entry.
func filterGlossary(entries []GlossaryEntry, query string) []GlossaryEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}

	var matches []GlossaryEntry
	for _, entry := range entries {
		haystack := strings.ToLower(strings.Join(
			[]string{entry.Term, entry.Category, entry.Summary, entry.Example}, " "))
		if strings.Contains(haystack, q) {
			matches = append(matches, entry)
		}
	}
	return matches
}

// docsHubView builds the hub's static content. The anchors are stable because
// help bubbles elsewhere in the app deep-link to them.
func docsHubView() *DocsHubView {
	return &DocsHubView{
		QuickJumps: []DocsJumpView{
			{Label: "Grading", Href: "#sys-grading", Summary: "What price tags, the book's cut, and callouts check."},
			{Label: "Odds", Href: "#sys-odds", Summary: "Implied chance, vig, and price edge."},
			{Label: "Live", Href: "#sys-live", Summary: "How progress and hit chance move."},
			{Label: "Glossary", Href: "/docs/glossary", Summary: "Every term in plain words."},
		},
		Sections: []DocsSectionView{
			{
				ID:      "grading",
				Title:   "How grading works",
				Summary: "Every leg gets a Hit chance and a Price tag. The slip gets a book's cut, one callout when something stands out, and a construction review. Every finding is a heads-up, never a gate.",
				Points: []string{
					"Hit chance is the fair no-vig chance when the books price the leg, or the chance its price implies.",
					"Price tag compares your price with the median book using measured rows: heavy chalk, measured hold, key numbers, and the gap to the market (Good Price, Fair Price, or Rip Off).",
					"The book's cut shows what the sportsbook keeps across the ticket; at most one callout names the biggest problem.",
					"The construction review flags Red, Yellow, Note, and Green combinations, and pacing shows when the legs kick off.",
				},
				Links: []DocsLinkView{
					{Label: "Hit chance and Price tags", Href: "/docs/grading#value-grade"},
					{Label: "What price edge means", Href: "/docs/glossary#term-price-edge"},
				},
			},
			{
				ID:      "odds",
				Title:   "Odds, implied chance, and edge",
				Summary: "American odds turn into a chance. Removing the book's margin gives a fair chance to compare against.",
				Points: []string{
					"-110 means risking $110 to win $100. +150 means $100 wins $150.",
					"Implied chance is the probability a single price suggests.",
					"De-vigging splits a two-sided market back into fair chances that add up to 100%.",
					"Price edge is the gap between your price and the reference price from other books.",
				},
				Links: []DocsLinkView{
					{Label: "Implied probability", Href: "/docs/glossary#term-implied-prob"},
					{Label: "De-vig", Href: "/docs/glossary#term-de-vig"},
					{Label: "Reference odds", Href: "/docs/glossary#term-reference-odds"},
				},
			},
			{
				ID:      "live",
				Title:   "Live progress and hit chance",
				Summary: "During a game the slip shows how each leg is tracking from the clock, score, and box score.",
				Points: []string{
					"Live progress moves as plays land. It does not change the leg's grade.",
					"Live hit chance estimates the odds the leg still cashes from here.",
					"A leg can look ahead early and still lose, or look behind and still win.",
				},
				Links: []DocsLinkView{
					{Label: "Push and void", Href: "/docs/glossary#term-push-void"},
				},
			},
			{
				ID:      "autograde",
				Title:   "Automatic grading",
				Summary: "When a game goes final, legs grade themselves from the box score. You can still correct a call by hand.",
				Points: []string{
					"Won and lost come from the final stat line against your number.",
					"A push ties the number and returns the stake. A void leg drops out of the slip.",
					"Needs grading means the app could not settle the leg and wants your call.",
					"Custom legs the data does not cover wait for a manual result.",
				},
				Links: []DocsLinkView{
					{Label: "Push and void", Href: "/docs/glossary#term-push-void"},
				},
			},
			{
				ID:      "sources",
				Title:   "Where the numbers come from",
				Summary: "Lines, usage, ratings, and scores come from public feeds.",
				Points: []string{
					"Game lines come from the Odds API. Player props come from The Parlay API.",
					"ESPN supplies scores, injuries, and box scores. nflverse supplies usage and efficiency.",
					"Lines refresh on game-day mornings and again when you open a pick screen or a game.",
					"Every rule is plain Go. The app never calls an LLM.",
				},
				Links: []DocsLinkView{
					{Label: "Target share", Href: "/docs/glossary#term-target-share"},
				},
			},
			{
				ID:      "export",
				Title:   "Export to your sportsbook",
				Summary: "Copy a clean list of legs and odds into your sportsbook's bet slip. The app never places the bet or moves money.",
				Points: []string{
					"An export lists each leg's market, selection, and price.",
					"Odds, boosts, and stake stay in your hands at the book.",
					"The app tracks slips. People place them.",
				},
			},
		},
		FAQ: []DocsFAQView{
			{
				Question: "Why is every pick still allowed?",
				Answer:   "The analyzer is a sharp friend, not a gatekeeper. Price tags, the cut, and warnings point at risk, and a person makes the call.",
			},
			{
				Question:  "Why did my check change?",
				Answer:    "The cut, price tags, and callout read the latest lines, injuries, weather, and usage. When those move, the check moves with them.",
				LinkLabel: "How the checks work",
				LinkHref:  "#sys-grading",
			},
			{
				Question:  "What do the pills on a leg mean?",
				Answer:    "The tinted percent is the chance the leg lands. Good Price and Rip Off badges compare the price with the market and open a receipt in place. A Fair Price leg has no badge; its verdict and rows sit in the Hit chance receipt.",
				LinkLabel: "Hit chance and Price tags",
				LinkHref:  "/docs/grading#value-grade",
			},
			{
				Question: "Do you place bets or hold money?",
				Answer:   "No. The app tracks slips and shows numbers. You place the bet at your own sportsbook.",
			},
			{
				Question:  "How fresh are the lines?",
				Answer:    "Game lines refresh on game-day mornings and again when you open a pick screen. Props load when you open a game.",
				LinkLabel: "Where the numbers come from",
				LinkHref:  "#sys-sources",
			},
			{
				Question: "Why does a leg show no Price tag?",
				Answer:   "Custom or unmatched legs stay ungraded when the feeds do not carry that market. They still count toward the slip.",
			},
			{
				Question: "Who can see my slip?",
				Answer:   "Only the members of your group. Sign-in is Google, and the app has no separate accounts or permissions.",
			},
			{
				Question: "What does the app record about me?",
				Answer:   "Signed-in use writes three structured logs: a page view with your account number, short name (first name and last initial), and screen; screen time with active seconds on that screen; and button taps with the control name and count. A separate tap-timing log carries only a route label and timings, with no account. Those logs carry no email, full last name, URL, or slip text, though ordinary server request logs do record the addresses you visit. Only the people who run the app's Google Cloud project can see these logs and the dashboard, not other members, and no outside analytics service is used. Logs expire after 30 days; metric labels follow Cloud Monitoring's retention.",
			},
		},
	}
}

// glossaryEntries is the static term list. Slugs must stay unique because each
// one is an anchor other screens deep-link to.
var glossaryEntries = []GlossaryEntry{
	{
		Slug:     "implied-prob",
		Term:     "Implied probability",
		Category: "Odds",
		Summary:  "The chance a single price suggests. A -110 price implies about 52.4%.",
		Example:  "At -110, a leg has to hit more than 52.4% of the time to make money.",
		AutoLink: []string{"implied probability", "implied chance"},
	},
	{
		Slug:     "hit-chance",
		Term:     "Hit chance",
		Category: "Odds",
		Summary:  "The percent chance a single leg lands, based on the fair market price when one exists. Without a fair reference, it falls back to the chance the price itself implies.",
		Example:  "If fair odds say a leg lands 52% of the time, the badge shows 52%.",
		Contexts: map[string]string{
			"leg":         "This badge is the fair chance of this leg landing, the same percent its price is compared against.",
			"leg-implied": "This badge comes from the price alone, not from a de-vigged market fair reference.",
			"live":        "This badge follows the game as it plays and updates while the leg is still alive.",
		},
	},
	{
		Slug:     "combined-chance",
		Term:     "Combined chance",
		Category: "Odds",
		Summary:  "The percent chance the whole ticket lands. Every leg has to win, so the combined chance is the product of each leg's chance.",
		Example:  "Two legs at 50% each combine to a 25% chance for the ticket.",
		Contexts: map[string]string{
			"combined":         "This badge is the chance that every leg on the ticket lands together.",
			"combined-implied": "This badge multiplies the chances the prices alone imply, with no de-vigged market reference.",
		},
	},
	{
		Slug:     "de-vig",
		Term:     "De-vig",
		Category: "Odds",
		Summary:  "Removing the sportsbook's built-in margin from both sides of a market to estimate a fair chance.",
		Example:  "-110 and -110 imply 104.8% together. De-vigging splits that back into 50% each.",
		AutoLink: []string{"de-vig", "de-vigged", "de-vigging"},
	},
	{
		Slug:     "price-edge",
		Term:     "Price edge",
		Category: "Odds",
		Summary:  "The gap between the price you took and the reference price from other books. Positive edge means you beat the market.",
		Example:  "You take +105 while the reference price sits at -108.",
		AutoLink: []string{"price edge"},
	},
	{
		Slug:     "ev",
		Term:     "Positive expected value (+EV)",
		Category: "Odds",
		Summary:  "A bet paying more than its fair chance says it should over many tries. Shown only when a real market fair reference (sharp, consensus, or two-way) puts the edge at 0.5% or higher.",
		Example:  "If fair odds are +100 (50%) and a book offers +110, the bet is +5% EV.",
		AutoLink: []string{"+EV", "positive expected value"},
	},
	{
		Slug:     "good-price",
		Term:     "Good Price",
		Category: "Odds",
		Summary:  "The top Price tag: the leg beats the market on a measured row, such as a good key number or a better price than the median book, and clears the measured bar with no material measured problem. Estimated hold is only a note and never earns it.",
		Example:  "A low-hold spread at a friendly number can earn Good Price.",
	},
	{
		Slug:     "promising-picks",
		Term:     "Promising Picks",
		Category: "Usage & efficiency",
		Summary:  "A leg backed by at least two of four qualifying football stats cues (usage with at least a 10% and minimum absolute gap between expected and actual output, defense EPA matchup, vacated usage, or red-zone role) — or a cold-L5 Bounce-back paired with favorable usage or defense — not priced as a Rip Off, and not on a 4/5 or 5/5 hot streak (books already price recent hot streaks into the line). Context chips like Last 5, game environment, NGS separation, and Revenge game add flavor on qualifying picks without widening the gate.",
		Example:  "A receiver facing a weak pass defense with an injured teammate freeing up targets — at a Fair or Good price — qualifies.",
	},
	{
		Slug:     "vig",
		Term:     "Vig (hold)",
		Category: "Odds",
		Summary:  "The sportsbook's built-in fee, seen when both sides' implied chances add up past 100%. Lower vig means a fairer deal.",
		Example:  "-110 on both sides adds up to 104.8%, so the vig is about 4.8%.",
		AutoLink: []string{"vig"},
	},
	{
		Slug:     "book-cut",
		Term:     "Book's cut",
		Category: "Odds",
		Summary:  "The share of a fair payout the sportsbook keeps across a whole ticket, shown as dollars per $100. Each leg's cut uses its measured hold or a typical hold when no two-way price exists, and the ticket cut multiplies the legs.",
		Example:  "A two-leg ticket whose legs each give up about 4.5% reads \"Book keeps about $8 of every $100\".",
	},
	{
		Slug:     "callout",
		Term:     "Callout",
		Category: "Odds",
		Summary:  "The one problem worth raising on a slip: a Red construction finding, then a Rip Off leg, then a long build that pays little. A clean slip has no callout.",
		Example:  "An underdog spread beside the opponent's moneyline gets a callout naming the conflict.",
	},
	{
		Slug:     "hold-drag",
		Term:     "Hold drag",
		Category: "Odds",
		Summary:  "The extra cut a sportsbook takes on this market above a normal 5% hold. A measured two-way hold drags down the Price tag; an estimated one is only a note.",
		Example:  "A prop priced -115 on both sides carries about 7% hold, so it gets a hold drag note.",
		AutoLink: []string{"Hold drag", "hold drag"},
	},
	{
		Slug:     "fair-odds",
		Term:     "Fair odds",
		Category: "Odds",
		Summary:  "What a bet would pay once the sportsbook's vig is stripped away, based on the de-vigged market probability.",
		Example:  "A -110 / -110 coin flip has fair odds of +100 (50%).",
		Contexts: map[string]string{
			"research-preview-pricing": "In this preview, Fair is the no-vig fair chance compared with the best book's break-even chance. The percent is the gap; a minus means the price asks for more than the fair chance.",
		},
		AutoLink: []string{"fair odds"},
	},
	{
		Slug:     "reference-odds",
		Term:     "Reference odds",
		Category: "Odds",
		Summary:  "The median price across the books your group uses for the same market, player, side, and line.",
		Example:  "Three books show -105, -110, and -115, so the reference is -110.",
		AutoLink: []string{"reference odds", "reference price"},
	},
	{
		Slug:     "xyds",
		Term:     "Expected yards (xYds)",
		Category: "Usage & efficiency",
		Summary:  "How many receiving or rushing yards an average player would gain from the exact same targets and carries, based on where they happened.",
		Example:  "A receiver with 95 actual yards on 60 xYds got a boost from big plays after the catch.",
		AutoLink: []string{"xYds", "expected yards"},
	},
	{
		Slug:     "expected-interceptions",
		Term:     "Expected interceptions (Exp INTs)",
		Category: "Usage & efficiency",
		Summary:  "How many interceptions an average quarterback would throw on the same throws, based on where the pass went and who was covering.",
		Example:  "A QB with 1 pick on 2.4 expected interceptions has been a little lucky.",
		AutoLink: []string{"expected interceptions", "Exp INTs"},
	},
	{
		Slug:     "cpoe",
		Term:     "CPOE",
		Category: "Usage & efficiency",
		Summary:  "Completion percentage over expected. How often a QB completes throws compared with an average QB facing the same throw difficulty.",
		Example:  "+4.0% CPOE means the QB completes 4% more passes than expected.",
		AutoLink: []string{"CPOE"},
	},
	{
		Slug:     "epa",
		Term:     "EPA",
		Category: "Usage & efficiency",
		Summary:  "Expected points added. A per-play measure of how much a play helped the offense.",
		Example:  "0.15 EPA per dropback is a strong passing day.",
		AutoLink: []string{"EPA"},
	},
	{
		Slug:     "wopr",
		Term:     "WOPR",
		Category: "Usage & efficiency",
		Summary:  "A weighted blend of target share and air yards share that estimates how much of the passing offense runs through a player.",
		Example:  "A 0.72 WOPR receiver sees a big slice of the targets and the downfield work.",
		AutoLink: []string{"WOPR"},
	},
	{
		Slug:     "target-share",
		Term:     "Target share",
		Category: "Usage & efficiency",
		Summary:  "The share of a team's pass targets that goes to one player.",
		Example:  "Eight of the team's 32 targets is a 25% target share.",
		AutoLink: []string{"target share"},
	},
	{
		Slug:     "snap-share",
		Term:     "Snap share",
		Category: "Usage & efficiency",
		Summary:  "The share of the team's offensive snaps a player is on the field for.",
		Example:  "A back at 65% snap share usually sees most of the backfield work.",
		AutoLink: []string{"snap share"},
	},
	{
		Slug:     "carry-share",
		Term:     "Carry share",
		Category: "Usage & efficiency",
		Summary:  "The share of a team's rushing attempts that go to one player.",
		Example:  "A running back with 60% carry share gets three of every five designed runs.",
		AutoLink: []string{"carry share"},
	},
	{
		Slug:     "rz-opps",
		Term:     "Red-zone opportunities (RZ Opps)",
		Category: "Usage & efficiency",
		Summary:  "Carries plus targets inside the opponent's 20-yard line, where most touchdowns happen.",
		Example:  "Four red-zone opportunities in a game means the player had four chances to score close to the goal line.",
		AutoLink: []string{"RZ Opps", "red-zone opportunities"},
	},
	{
		Slug:     "gp",
		Term:     "Games played (GP)",
		Category: "Usage & efficiency",
		Summary:  "How many games the player has appeared in this season. Small samples can swing wildly week to week.",
		Example:  "14 GP means the stats come from 14 games played this season.",
	},
	{
		Slug:     "def-snap-share",
		Term:     "Defensive snap share",
		Category: "Usage & efficiency",
		Summary:  "The share of the team's defensive snaps a defender is on the field for.",
		Example:  "A pass rusher at 80% defensive snap share is on the field for almost every defensive down.",
		AutoLink: []string{"defensive snap share"},
	},
	{
		Slug:     "air-yards",
		Term:     "Air yards",
		Category: "Usage & efficiency",
		Summary:  "How far a pass travels downfield from the line of scrimmage to the catch point, before the receiver runs after the catch.",
		Example:  "A 30-yard pass caught at the 30 has 30 air yards; a screen caught behind the line has negative air yards.",
		AutoLink: []string{"air yards"},
	},
	{
		Slug:     "adot",
		Term:     "Average depth of target (aDOT)",
		Category: "Usage & efficiency",
		Summary:  "The average distance downfield a quarterback's throws travel, from the line of scrimmage to the catch point.",
		Example:  "A 9.0-yard aDOT means throws average about nine yards past the line.",
		AutoLink: []string{"aDOT", "average depth of target"},
	},
	{
		Slug:     "yac",
		Term:     "Yards after catch (YAC)",
		Category: "Usage & efficiency",
		Summary:  "How far a receiver runs with the ball after securing the catch.",
		Example:  "A short pass caught at the line and taken 20 yards has 20 YAC.",
		AutoLink: []string{"YAC", "yards after catch"},
	},
	{
		Slug:     "yac-over-expected",
		Term:     "YAC over expected (YAC+)",
		Category: "Usage & efficiency",
		Summary:  "How many extra yards after catch a receiver gains beyond what an average player would get on the same catches and coverage.",
		Example:  "+1.2 YAC+ means the receiver adds a little over a yard after the catch beyond expectation.",
		AutoLink: []string{"YAC+", "YAC over expected"},
	},
	{
		Slug:     "explosive-plays",
		Term:     "Explosive plays",
		Category: "Usage & efficiency",
		Summary:  "Long gains of 20 or more yards. They swing games but are harder to repeat week to week.",
		Example:  "Three 25-yard catches count as three explosive plays.",
		AutoLink: []string{"explosive plays", "explosive play"},
	},
	{
		Slug:     "separation",
		Term:     "Separation",
		Category: "Usage & efficiency",
		Summary:  "Next Gen Stats separation. The average yards a receiver is open from the nearest defender when the ball arrives.",
		Example:  "A receiver averaging 3.5 separation gets more breathing room than one at 1.8.",
	},
	{
		Slug:     "time-to-throw",
		Term:     "Time to throw",
		Category: "Usage & efficiency",
		Summary:  "How long a quarterback holds the ball before throwing, on average. Quick throws suit short passing games, while longer times let deep routes develop.",
		Example:  "A 2.4-second time to throw points to a quick, rhythm-based passing attack.",
		AutoLink: []string{"time to throw"},
	},
	{
		Slug:     "tight-window-pct",
		Term:     "Tight-window %",
		Category: "Usage & efficiency",
		Summary:  "Next Gen Stats aggressiveness. The share of a quarterback's throws into tight coverage, where the nearest defender is right on the receiver.",
		Example:  "A 20% tight-window rate means about 20% of the throws had little room to fit.",
		AutoLink: []string{"tight-window %", "tight-window rate", "tight-window"},
	},
	{
		Slug:     "stacked-box",
		Term:     "Stacked box %",
		Category: "Usage & efficiency",
		Summary:  "How often a running back faces eight or more defenders in the box, which makes rushing yards harder to earn.",
		Example:  "A back facing a stacked box on 35% of carries finds less room than one at 15%.",
		AutoLink: []string{"stacked box %", "stacked box"},
	},
	{
		Slug:     "ryoe",
		Term:     "Rush yards over expected (RYOE)",
		Category: "Usage & efficiency",
		Summary:  "How many rushing yards a back gains beyond what the blocking and situation predict, per carry.",
		Example:  "+0.8 RYOE per carry means the back adds nearly a yard beyond an average runner on the same runs.",
		AutoLink: []string{"RYOE", "rush yards over expected"},
	},
	{
		Slug:     "pace",
		Term:     "Pace",
		Category: "Usage & efficiency",
		Summary:  "Plays per game. A faster team snaps the ball more often, which gives its players more chances to produce.",
		Example:  "A team at 68 plays per game runs more snaps than one at 58.",
	},
	{
		Slug:     "pass-rate",
		Term:     "Pass rate",
		Category: "Usage & efficiency",
		Summary:  "The share of a team's offensive plays that are passes rather than runs.",
		Example:  "A 62% pass rate means the team throws on about 62% of its plays.",
		AutoLink: []string{"pass rate"},
	},
	{
		Slug:     "pass-rush",
		Term:     "Pass rush",
		Category: "Usage & efficiency",
		Summary:  "Sacks plus quarterback hits. It shows how often a defense pressures the passer, and how often an offensive line allows pressure.",
		Example:  "Four sacks and six quarterback hits is ten pressures in a game.",
		AutoLink: []string{"pass rush"},
	},
	{
		Slug:     "sgp-tax",
		Term:     "SGP tax",
		Category: "Betting",
		Summary:  "The extra payout trim sportsbooks take when you stack correlated legs from the same game into one parlay.",
		Example:  "Pairing a QB passing over with his WR1 over often pays less than multiplying their solo odds.",
		Contexts: map[string]string{
			"sgp-tax-note":    "This note shows up when legs share a game. Sportsbooks trim the combined payout because those legs tend to rise and fall together.",
			"same-game-stack": "A same-game stack bundles legs from one game, so the book usually trims the combined price with the SGP tax.",
		},
		AutoLink: []string{"SGP tax", "SGP-tax"},
	},
	{
		Slug:     "key-numbers",
		Term:     "Key numbers",
		Category: "Betting",
		Summary:  "The margins that decide the most games, such as 3, 7, 10, and 14. A line sitting on one is harder to beat.",
		Example:  "Laying -3 pushes on a 3-point win. Laying -2.5 does not.",
		AutoLink: []string{"key numbers", "key number"},
	},
	{
		Slug:     "line-drift",
		Term:     "Line drift",
		Category: "Betting",
		Summary:  "How far a line or price has moved since it opened.",
		Example:  "A spread that opened -2.5 and now sits -3.5 drifted a full point.",
		AutoLink: []string{"line drift"},
	},
	{
		Slug:     "chalk",
		Term:     "Chalk",
		Category: "Betting",
		Summary:  "A heavy favorite with a short price. Stacking chalk legs makes a parlay pay less for the risk.",
		Example:  "A -400 moneyline leg adds little to a parlay's payout.",
	},
	{
		Slug:     "correlation",
		Term:     "Correlation",
		Category: "Betting",
		Summary:  "When two legs rise or fall together. Same-game legs are often correlated in ways a parlay price may not reflect.",
		Example:  "A quarterback's passing yards and his top receiver's catches tend to rise together.",
		Contexts: map[string]string{
			"pair-readout": "This card compares how often pairs like these landed together in past games with multiplying their chances. It is an average of past pairs, not a prediction for this ticket.",
		},
	},
	{
		Slug:     "push-void",
		Term:     "Push and void",
		Category: "Betting",
		Summary:  "A push ties the number and returns the stake. A void leg does not count at all.",
		Example:  "BUF -3 with a 3-point win pushes. A canceled game voids the leg.",
	},
	{
		Slug:     "kelly",
		Term:     "Kelly-inspired sizing",
		Category: "Betting",
		Summary:  "A staking approach that scales your bet size to the odds. Likelier bets get closer to your full unit; long shots get a smaller slice so losing streaks hurt less.",
		Example:  "With a $100 balance and a 5% base unit ($5), a -110 bet might suggest around $5 while a +400 long shot suggests less.",
	},
	{
		Slug:     "units",
		Term:     "Units (u)",
		Category: "Betting",
		Summary:  "A shorthand for your standard bet size, written as u. Sizing in units lets friends compare risk fairly no matter how much money each person tracks.",
		Example:  "If your balance is $100 and 1u is 5%, then 1u = $5, 0.5u = $2.50, and 2u = $10.",
	},
	{
		Slug:     "slate-scope",
		Term:     "Slate scope",
		Category: "App",
		Summary:  "Which games a slip can pick from: the full week or just one game day's slate.",
		Example:  "A full-week slip can use Sunday and Monday games. A slate slip stays on one date.",
		AutoLink: []string{"slate scope"},
	},
}

// glossaryBySlug indexes glossaryEntries by slug so termTip stays in sync with
// /docs/glossary.
var glossaryBySlug = func() map[string]GlossaryEntry {
	out := make(map[string]GlossaryEntry, len(glossaryEntries))
	for _, entry := range glossaryEntries {
		out[entry.Slug] = entry
	}
	return out
}()
