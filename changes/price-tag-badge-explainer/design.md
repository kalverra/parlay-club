# Design: Explain price tag badges

## Key decisions

**Approach:** reuse what the chance badge explainer builds. This change depends on it, so the card's context note, extra
link, standalone trigger, and acting-control guard already exist and no script is added here. It adds glossary entries
for the two tags that lack one, a lead link and a further-reading link inside the existing Price tag receipt, and the
same anchor trigger on the few Price tag badges that sit as plain text with no control around them. Badges inside an
acting control stay plain. Ruled out: a Price-tag-specific popup, one registry entry with three context notes for three
tags (one term per tag matches the existing `good-price` entry), and touching the pick cells, whose grade is carried by
a cell style rather than a badge.

**Touches:** `glossaryEntries` in `internal/web/docs.go`; `leg-value-pill` and a new explain-trigger call in
`web/templates/partials.html`; the Price tag spans in `web/templates/record_parts.html` and `market_eval.html`; a view
helper in `internal/web/review.go`; tests in `internal/web`. Must not change: how Price tags are scored and which legs
get one, the receipt's score, verdict, and scoring rows, the Hit chance explainer entries and call sites, the
`data-value-pill` slug values other code reads, and the pick cell grade styles.

**Done when:**

- Every Price tag receipt shows what the tag compares and why it applies, in plain words, with a link to the Price tag
  section of Grading & Rules that returns to the screen the person came from, and keeps its score, verdict, and rows.
- A Price tag badge that sits as plain text outside any control opens the shared card on tap, with the same content.
- A Price tag inside a pick cell, a leg row, a card link, or a summary does nothing on its own, and the tap does what
  the control does.
- No new client script exists; the card behavior is the chance badge explainer's.

## Context

Price tags arrive as `analyzer.PriceTag`, one of `Good Price`, `Fair Price`, or `Rip Off`, with a `Slug()` of `good`,
`fair`, or `rip_off`. `valuePillView` turns an analyzer grade into `ValuePillView`, carrying the tag label, that slug,
the CSS class from `priceTagClass`, the score, the verdict sentence, and the scoring rows. Two shapes reach the page:

- `leg-value-pill`, a `details` whose summary is the tag badge and whose content (`data-value-receipt`) is the fuller
  receipt. It renders through `leg-review-pills` on slip rows, the tray, and research, and through
  `leg-live-review-pills` on the Live screen. Those summaries are themselves the control, so they count as acting
  controls: the receipt opens, and this change adds to its content.
- Plain spans that print the tag with its class, in two Record Book rows and on the market eval page. These are free and
  become the trigger.

Everywhere else a Price tag is not a tappable badge: pick cells carry their grade through the `ui-ticket-cell` `--good`,
`--fair`, and `--ripoff` styles, game cards show a count badge inside a card link, and best-fit cards show their own fit
tags, which are not Price tags.

The registry already has `good-price`, whose summary names the 88 cutoff and what moves the score. `fair-price` and
`rip-off` do not exist. Glossary slugs are hyphenated, and the analyzer's `rip_off` slug is not, so the design keeps
them apart: `PriceTag.Slug()` values stay untouched and a new helper maps a tag to its glossary slug.

The builder redesign turns its sheet rows into disclosures with display-only tag labels and moves the receipt into the
row's content, where this change's links then appear. Either change can land first.

## Approach

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    PILL["Price tag pill<br/>details summary"] --> RCPT["Receipt<br/>score, verdict, rows"]
    SPAN["Plain tag span<br/>Record Book, market eval"] -->|tap| NONE["Nothing"]
    INNER["Tag inside a cell style,<br/>card link, or row summary"] -->|tap| ACT["The control's action"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    PILL2["Price tag pill"] --> RCPT2["Receipt: score, verdict, rows<br/>+ lead link + further reading (new)"]
    SPAN2["Plain tag span"] -->|"anchor trigger (new)"| CARD["Shared card<br/>plain meaning, further reading"]
    INNER2["Tag inside an acting control"] -->|tap| ACT2["The control's action (unchanged)"]
    REG["Glossary registry<br/>fair-price, rip-off, good-price context (new)"] --> RCPT2
    REG --> CARD
  end
```

### Registry copy

`good-price` gains a `leg` context note. Two entries join it:

| Slug | Term | Context key | Lead |
| --- | --- | --- | --- |
| `good-price` | Good Price | `leg` | scores 88 or higher |
| `fair-price` | Fair Price | `leg` | scores 85 to 87 |
| `rip-off` | Rip Off | `leg` | scores 84 or lower |

Each summary says in plain words that the tag compares this leg's price with the market, and names the things that move
it (heavy chalk, hold, key numbers, the gap to the median book) without promising an outcome. The cutoffs match the
grading guide and the developer glossary. No entry gets an `AutoLink` phrase. Existing registry tests cover slug
uniqueness, the anchor, and the terms payload.

### Receipts

`leg-value-pill` keeps its disclosure and its rows. Inside `data-value-receipt`, before the score and verdict, it gains
a short lead as a drill link to the tag's glossary entry and a plain link to Grading & Rules:

```html
<div data-value-receipt>
  <p><a data-term-drill="rip-off" data-term-drill-context="leg"
        href="/docs/glossary?from=…#term-rip-off">What Rip Off means</a></p>
  <p class="text-xs font-semibold">Rip Off · 71/100</p>
  <p>…existing verdict…</p>
  <!-- existing rows -->
  <a href="/docs/grading#value-grade">Further reading: Grading &amp; Rules</a>
</div>
```

The drill link is the existing pattern for content inside a disclosure: a floating standalone card anchored to the link,
the glossary as its fallback. The further-reading link is a real link, so it works with no script and gets its return
path from the same rewriter the card uses.

### Free badges

A small view helper in `internal/web/review.go` maps a tag to its glossary slug and builds the trigger view, so no
template hard-codes a slug:

```go
// priceTagTermSlug maps an analyzer tag to its glossary entry. The analyzer's
// own Slug ("rip_off") is CSS and data-attribute vocabulary, not a glossary anchor.
func priceTagTermSlug(tag analyzer.PriceTag) string {
	switch tag {
	case analyzer.PriceTagGood:
		return "good-price"
	case analyzer.PriceTagFair:
		return "fair-price"
	case analyzer.PriceTagRipOff:
		return "rip-off"
	}
	return ""
}
```

The two Record Book rows and the market eval page render the tag through the chance change's explain trigger with a
`data-price-explain` marker, the tag's glossary slug, the `leg` context, the label `Further reading: Grading & Rules`,
and `/docs/grading#value-grade` as the link. The badge keeps its existing tag class. The game card count badges, which
sit inside a card link, keep their plain spans, and the pick cells are untouched.

The acting-control rule from the chance change applies unchanged: the server never renders a trigger inside an acting
control, and the client guard already refuses to open a card for one.

## Verification

Unit and template tests:

- `priceTagTermSlug` maps each analyzer tag and returns empty for an empty tag.
- The three registry entries exist with the `leg` context, unique slugs, non-empty summaries that state the cutoff, and
  no auto-link phrase; `/docs/terms.json` carries the context.
- `leg-value-pill` renders the lead drill link and the further-reading link with a return path, and still renders the
  score, verdict, and every scoring row.

Page-render guard, over the same fixture list the chance change uses:

- No `data-price-explain` anchor sits inside a `button`, `a[href]`, `summary`, `label`, a form control, or an existing
  term card, and each free surface that had a plain tag span now has a trigger.
- Game card count badges and pick cells still render no trigger.
- A slip row, the tray, and the Live screen still show the full receipt with its new links.

The static tests for the card, the guard, and swap closing come from the chance change and need no new assertions; this
change adds no script, which a test asserts by checking the standalone-card functions are unchanged in shape.

One line for the standard checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`.

Manual pass at 360px in two themes: open a Price tag receipt on a slip row, in the tray, and on Live, follow the lead
into the card and then to Grading & Rules and back; open a plain tag on a Record Book row and on the market eval page;
tap a game card and a pick cell and confirm neither opens a card; load with script disabled and confirm the lead goes to
the glossary and the further-reading link goes to the guide.

## Risks

- **Slug confusion.** The analyzer's `rip_off` and the glossary's `rip-off` are one underscore apart, and a template
  that passes the analyzer slug into the trigger would 404 the card into its no-script fallback. The helper is the only
  source and has its own test.
- **Copy that lectures or promises.** Three short entries, no auto-linking, and a phrase guard on the current summaries
  keep the card a five-second read; the existing grading guide is the long form.
- **Cutoff drift.** The registry, the grading guide, and the developer glossary state the same three cutoffs. The tests
  assert the numbers in the registry entries, so a change to one place fails until the others are read.
- **A trigger where a control acts.** The shared render guard covers `data-price-explain`, and its fixture list must
  include every page that shows a tag.
- **Receipt height.** A lead line and a link make every tag receipt taller on a phone. The lead is one line and the link
  sits at the end of the existing rows.

## TODO

### Phase 1: Registry copy and receipts that explain themselves

Complexity: low (three registry entries, a one-helper mapping, and two links added to one shared partial template)

Risk: low (the receipt's content stays and gains two links; template tests cover both)

- [ ] Add the `fair-price` and `rip-off` entries and the `leg` context note on `good-price`, add `priceTagTermSlug` with
      its unit test, and cover the entries and the terms payload in the registry tests.
- [ ] Add the lead drill link and the further-reading link inside `leg-value-pill`'s receipt, keeping the score,
  verdict, and rows, and assert both links and the existing rows in `pick_test.go`.
- [ ] Update the Price tag paragraphs in `docs/concepts/analyzer.md`.

### Phase 2: Plain tag badges explain themselves

Complexity: medium (a view helper's output reaches three template sites on two pages, each needing its return path)

Risk: medium (a trigger on the wrong site competes with a link or a row tap, and only the render guard and the manual
pass catch it)

- [ ] Render the plain Price tag spans in `record_parts.html` and `market_eval.html` through the shared explain trigger
      with the tag's glossary slug, the `leg` context, the further-reading label and href, and a `data-price-explain`
      marker.
- [ ] Extend the page-render guard to `data-price-explain` with presence assertions for both pages and absence
  assertions for game cards and pick cells.
- [ ] Update the Record Book and market eval paragraphs in `docs/concepts/record-book.md` and
      `docs/reference/routes.md`.
