# Design: Three type roles for every screen

## Key decisions

**Approach:** Define three role classes once in the shared component layer — page title, section label, card title —
each setting type only (family, size, weight, line height, case, tracking) and no color. Templates keep their existing
text color utility, so the roles do not fight the palette contract that `contrast-safe-themes` lands. The section label
is the small uppercase mono style the group list already proves. Every heading tag in a template carries exactly one
role, and a heading that is none of the three stops being a heading tag. A contract test pins the role classes in the
stylesheet sources and in the compiled stylesheet, and a heading guard keeps new headings on the roles.

**Ruled out:**

- **Roles that also set a color.** A role that picks its own ink duplicates the palette, couples this change to the
  theme tokens, and hides which surface the heading sits on. Type in the role, color at the call site.
- **New Tailwind size tokens or a changed type scale.** Sizes stay exactly where they are: 20px/18px for a page title,
  12px for a section label, 14px for a card title. Only the ownership moves.
- **A fourth role for the small `text-2xs` mono labels in the Record Book.** Those are section labels at the smallest
  legal size; a fourth role would make the system harder to apply, which is what the proposal rejected.
- **Leaving roles to each template.** That is how the three drifted within one step of each other.
- **Rewriting headings to `div`s with role classes.** A heading tag is real structure for assistive tech; only a heading
  that is not a title or a label loses its tag.

**Touches:** `web/tailwind/components/primitives.css`, `web/static/app.css` (regenerated), the heading tags in
`web/templates/**`, the heading class strings in `internal/web/*.go`, `internal/web/template_components_test.go`,
`web/embed_test.go`, `ARCHITECTURE.md`, and `docs/concepts/phone-ui.md`.

**Must not change:** the font families each theme uses; the size of any price, Hit chance, line, or chart text; padding,
gaps, row heights, and the density tokens; the 11px text floor and the 12px floor for prices and chances; the 64px row
budget and the first-item budget; the import order in `web/tailwind/input.css`; and any analyzer math, Hit chance, or
Price tag.

**Done when:** every screen uses the three roles for its structure, section labels read as distinct from the cards under
them, and no heading outside the three roles remains; no text sits below 11px and prices and chances stay at 12px or
more; the phone audit stays green for the default themes at all three viewports; and a screenshot review at `360 × 800`,
`412 × 915`, and `448 × 997` in `paper-turf` and `almanac` shows structure a person can read at a glance.

## Context

### Where type lives today

Headings are built from Tailwind utilities inside each template's `class` attribute. Across `web/templates/**` there are
197 heading tags (`39` `h1`, `98` `h2`, `55` `h3`, `5` `h4`) spread over about twenty files, and they cluster into a few
shapes:

| Shape today | Count | Role it really is |
| --- | --- | --- |
| `text-sm font-semibold text-ink` | 56 | card title |
| `text-base font-semibold` | 23 | section heading |
| `ui-identity-wrap font-display text-lg font-semibold leading-tight sm:text-xl` | 11 | page title |
| `text-xs font-semibold uppercase tracking-wide text-ink-muted` | 11 | section heading (already close to the label) |
| `font-mono text-2xs font-bold uppercase tracking-wide text-ink-muted` | 9 | section label at the smallest size |
| `text-xl font-semibold` | 8 | page title |
| `font-display text-lg font-semibold` | 8 | page title or section heading |
| `font-mono text-xs font-bold uppercase tracking-wide text-page-muted` | 2 | section label (the proven style) |
| `sr-only` | 2 | a heading for assistive tech only |

Three of these shapes differ by one size step, which is the problem: a group of cards and a single card read the same.
One heading class string also comes from Go (`internal/web/record.go` builds a
`font-mono text-sm sm:text-base font-semibold tabular-nums text-ink` class), so the conversion has to reach
`internal/web` too.

### The pattern that already works

The `group-list` partial in `web/templates/partials.html` labels its sections with
`font-mono text-xs font-bold uppercase tracking-wide text-page-muted` ("SELECT MODE", "MULTIPLAYER · YOUR GROUPS"). That
page reads faster because the label is distinct from the cards under it. The section label role is that style.

### The component layer

`web/tailwind/components/primitives.css` holds the shared phone density primitives in `@layer components`: `.ui-card`,
`.ui-card-pad`, `.ui-row-list`, `.ui-row-item`, and `.ui-identity-wrap`. It is imported before the other component files
and well before `components/semantic.css`, which is why `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` in
`internal/web/template_components_test.go` can assert that the density primitives stay ahead of the semantic color
rules. Utilities in `@layer utilities` still override component classes, so a template can compose a role with a color
utility, `ui-identity-wrap`, or `truncate`.

### The budgets the roles must respect

- `TestMinimumTextSizeFloor` in `internal/web/static_test.go` fails on any `text-[…]` utility under 11px in the
  templates, the `internal/web` Go sources, or `web/static/app.js`, and asserts `--text-2xs` is `0.6875rem`.
- Prices, lines, and Hit chance stay at 12px or more; the roles never apply to them.
- The phone audit measures pick rows (`<= 64px`, `<= 80px` wrapped at `360px`), pick cells (`>= 44px`), the first market
  card within about `120px` of `#pick-detail`, visible text under 11px, and horizontal overflow.
- `docs/concepts/phone-ui.md` is at its budget, so any doc edit to it must be net-neutral or shrink it.

## Approach

### The three roles

The roles go in `web/tailwind/components/primitives.css`, next to the other shared phone primitives, so they keep the
load-bearing order (ahead of the semantic color rules, behind utilities) and stay overridable.

```css
@layer components {
  /* Page title: the one heading that names the screen. */
  .ui-page-title {
    font-family: var(--font-head);
    font-size: 1.125rem;
    font-weight: 600;
    line-height: 1.25;
  }

  /* Section label: names a group of cards, distinct from the cards under it. */
  .ui-section-label {
    font-family: var(--font-code);
    font-size: 0.75rem;
    font-weight: 700;
    line-height: 1rem;
    letter-spacing: 0.025em;
    text-transform: uppercase;
  }

  /* Card title: names one card. */
  .ui-card-title {
    font-size: 0.875rem;
    font-weight: 600;
    line-height: 1.25rem;
  }
}

@media (min-width: 640px) {
  .ui-page-title {
    font-size: 1.25rem;
  }
}
```

Each role carries exactly the declarations the utility shapes it replaces carry, so nothing moves in height:
`font-display text-lg font-semibold leading-tight sm:text-xl`, `font-mono text-xs font-bold uppercase tracking-wide`,
and `text-sm font-semibold`. No role sets `color`, `margin`, or `padding`, and none changes a size a person reads as a
number. The section label stays at 12px, above the 11px floor.

### How templates consume a role

A heading keeps its non-type classes and drops the type utilities the role now owns:

```html
<h2 class="ui-section-label text-page-muted">SELECT MODE</h2>
<h3 class="ui-card-title text-ink">Sunday Co-Op</h3>
<h1 class="ui-page-title ui-identity-wrap text-ink">Sunday Co-Op</h1>
```

- The role owns type. The class list keeps the color, `ui-identity-wrap`, `truncate`, and any `min-w-0` or spacing
  utility the element already had.
- A heading that is neither a page title, a section label, nor a card title (a small caption, a value, a chart legend
  title) stops being a heading tag and keeps its classes as a `<p>` or `<span>`.
- A `sr-only` heading stays a heading and takes no role; it has no visual role to play.
- A section label always names its color in the same class list, so a label on the page canvas reads `text-page-muted`
  and a label on a card reads a card ink. The color is the call site's job because only the call site knows the surface.
- The role is 12px, so an 11px `text-2xs` mono label that adopts `.ui-section-label` grows by one pixel. Where a
  measured row cannot take that pixel, the heading stops being a heading tag and keeps its own classes.

### What the contract test pins

`internal/web/template_components_test.go` gains one test that pins the roles the way the density primitives are pinned:

- The compiled `web/static/app.css` contains `.ui-page-title`, `.ui-section-label`, and `.ui-card-title` with their
  family, size, weight, line height, and, for the label, `text-transform` and `letter-spacing`, and none of the three
  carries a `color` declaration.
- Every role size is at least `0.75rem` (`12px`), so a role can never pull text under the price floor.
- The templates use each role at least once, so a role cannot be defined and forgotten.
- The roles sit in `@layer components` ahead of the semantic color rules, so the existing ordering assertion still
  holds.

`web/embed_test.go` adds the three classes to the shared-component list in `TestSharedComponentClassesCompiled`, which
pins them in the stylesheet sources as well as the compiled file.

### The heading guard, once every screen is converted

The closing phase adds a guard so new headings cannot drift back:

- Every `<h1>`, `<h2>`, `<h3>`, and `<h4>` opening tag in `web/templates/**` carries exactly one role class in its
  `class` attribute, unless the class list holds `sr-only`.
- Every heading class string in `internal/web/*.go` carries a role.
- Every class list holding `ui-section-label` also holds a `text-*` color utility.

The guard matches opening tags with a regular expression, the way `TestTemplatesMarkConfirmPulseTargets` in
`internal/web/static_test.go` finds the tag carrying an anchor, so a heading cannot hide behind a multi-line attribute.

### Keeping the budgets

- **11px floor:** every role is 12px or larger, and no role introduces an arbitrary `text-[…]` size, so
  `TestMinimumTextSizeFloor` keeps passing and the roles can never be the cause of a floor breach.
- **12px price and chance floor:** the roles apply to heading tags and never to prices, lines, Hit chance pills, or
  chart text, so those sizes are untouched; the audit's text-size checks still measure them.
- **Row budget:** a section label replaces a 16px/24px heading with a 12px/16px one, which is shorter. The risk runs the
  other way: uppercase mono text is wider, so a long label can wrap to two lines and grow a row. The fix is a shorter
  label or leaving that heading as a card title, never a taller row.
- **First-item budget:** smaller labels only pull the first item up. A screen that gained a label it did not have is
  audited before it lands.

### Before

```mermaid
flowchart LR
  TPL["heading tags in templates<br/>type utilities inline"] --> SHAPES["eight class shapes"]
  SHAPES --> FLAT["page, section, and card headings<br/>within one size step"]
  FLAT --> EYE["a group of cards reads like one card"]
  GROUP["group-list partial<br/>font-mono text-xs uppercase"] --> PROVEN["one screen reads faster"]
  PROVEN -.->|"unused everywhere else"| TPL
```

### After

```mermaid
flowchart LR
  CSS["primitives.css<br/>three role classes"] --> TPL["heading tags in templates<br/>one role + its color"]
  CSS --> TEST["contract test<br/>role classes, sizes >= 12px, no color"]
  TPL --> GUARD["heading guard<br/>every heading carries a role"]
  TPL --> AUDIT["phone audit<br/>rows, first item, text floor"]
  TPL --> SHOTS["screenshot review<br/>360 · 412 · 448"]
  GROUPLIST["group-list label<br/>now the shared section label"] --> CSS
```

### How a heading is converted

```mermaid
flowchart TD
  H["a heading tag"] --> Q1{"names the screen?"}
  Q1 -->|"yes"| PAGE["ui-page-title"]
  Q1 -->|"no"| Q2{"heads a group of cards?"}
  Q2 -->|"yes"| LABEL["ui-section-label + an explicit text color"]
  Q2 -->|"no"| Q3{"names one card?"}
  Q3 -->|"yes"| CARD["ui-card-title"]
  Q3 -->|"no"| Q4{"sr-only?"}
  Q4 -->|"yes"| KEEP["keep the heading, no role"]
  Q4 -->|"no"| DROP["drop the heading tag, keep the classes"]
```

### Order next to `contrast-safe-themes`

The roles set no color, so neither change waits for the other. If the palette change renames the card ink utilities
first, a section label's color utility is one of the new pair names; the guard only requires that a `text-*` color class
sits beside the role. If a screen changes in both changes, the palette change owns the color and this change owns the
role. Both edits touch `web/templates/**` and `docs/concepts/phone-ui.md`, so expect small merge conflicts.

## Verification

- `go test -short ./...` passes at every phase, including the role contract test, `TestMinimumTextSizeFloor`, and the
  heading guard once it lands.
- `go generate ./...` leaves no diff in `web/static/app.css`; `golangci-lint run ./...` and `rumdl check .` pass.
- `mise run phone-audit` stays green for the default themes, and `node scripts/phone-audit.ts --all-themes` reports no
  new `squeezed`, `clipped`, or `low-contrast` finding caused by a role (a label that grew a line shows up as a row or
  first-item failure).
- Negative checks, each tried once and reverted: a role with a `color` declaration fails the contract test; a role size
  under `0.75rem` fails it; a heading tag without a role fails the guard; a `ui-section-label` without a color utility
  fails the guard.
- Screenshot review with `mise run phone-review` at `360 × 800`, `412 × 915`, and `448 × 997` in `paper-turf` and
  `almanac`, plus one dark theme, on the week screen, a slip, the bankroll screen, the Record Book, and a research
  screen: the page title, the section labels, and the card titles are distinguishable at a glance, and no label wraps
  where it should not.
- Row and first-item numbers from the audit are recorded in each phase handoff, with the before and after first-item
  offsets for the screens that gained a section label.
- Standard: `go mod tidy`, `shellcheck`, `actionlint`, `betterleaks`.

## Risks

- **The wrong text gets the wrong role.** A card title promoted to a section label makes a screen noisier, and no test
  can tell. Mitigation: the conversion rule above, a diff a person can read, and the screenshot review at three
  viewports.
- **A long section label wraps and grows a row.** Uppercase mono at 12px is wider than the 16px semibold heading it
  replaces. Mitigation: the audit measures rows in every scenario; the fix is a shorter label or a card title, never a
  taller row.
- **A role duplicates a utility a template still carries.** A heading keeping `text-sm font-semibold` beside
  `ui-card-title` is harmless but leaves two sources of truth. Mitigation: the conversion drops the type utilities the
  role owns, and the guard passes only when a role is present, so the next author sees one shape.
- **Dense Record Book and research rows are tight.** Those templates put headings inside measured rows and next to chart
  text. Mitigation: convert the Record Book and research screens in their own phase, keep chart text and numbers out of
  scope, and audit the research and Record Book scenarios at all three viewports.
- **The heading guard can produce a false positive.** A heading split across lines, or a heading built by a Go helper,
  can slip past a regular expression. Mitigation: the guard matches opening tags the way the existing anchor test does,
  covers the Go class strings too, and lands last, after every screen is converted.
- **Two changes edit the same templates.** `contrast-safe-themes`, `pick-dock-slim`, `slip-leg-row-one-tap`,
  `one-accent-per-screen`, and `week-now-and-club` also touch them. Mitigation: phases are small and green, and the role
  classes are additive.
- **Docs are at budget.** `docs/concepts/phone-ui.md` cannot grow. Mitigation: every doc edit to it replaces a sentence
  or a bullet in place and the phase handoff shows the file did not get longer.

## TODO

### Phase 1: Add the three roles and adopt them in the shell

Complexity: low (three component classes in one stylesheet, one contract test, and a handful of template edits that copy
a pattern the group list already proves)

Risk: low (the classes are additive and sit behind utilities; a wrong size or line height changes a header height that
the layout tests and the audit already measure)

- [x] Add `.ui-page-title`, `.ui-section-label`, and `.ui-card-title` to `web/tailwind/components/primitives.css` with
      type only and no color, regenerate `web/static/app.css`, pin them in `internal/web/template_components_test.go`
      (declarations, size at least `0.75rem`, no `color`, used by a template, ahead of the semantic rules), and add the
      three classes to the shared-component list in `web/embed_test.go`.
- [x] Adopt `.ui-page-title` on the `<h1>` tags in `web/templates/layout.html` and the pages that share its shape, and
      `.ui-section-label` on the two labels in the `group-list` partial, dropping only the type utilities each role
      owns.
- [x] Record the three roles as part of the shared density system in `ARCHITECTURE.md` under "Phone-first layout and
      density", and add the role line to the shared density primitives list in `docs/concepts/phone-ui.md` without
      growing the file.

### Phase 2: Convert the core screens

Complexity: medium (dozens of headings across the week, home, slip, pick, live, bankroll, profile, groups, and pick-em
templates, each needing a role decision while two budgets hold)

Risk: medium (every core screen's structure changes at once; the contract tests catch a size or a missing role and the
audit catches row and first-item overruns, but a wrong role choice only shows in a screenshot)

- [x] Convert the heading tags in the core screen templates (`week.html`, `home.html`, `slip.html`, `slip_manage.html`,
      `pick.html`, `live.html`, `bankroll.html`, `profile.html`, `groups.html`, `pickem.html`, `login.html`,
      `join.html`, and the shared partials they render) to the three roles, following the conversion rule and dropping a
      heading tag that is none of the three.
- [x] Run the audit at all three viewports and fix any row or first-item budget the changed labels broke by shortening
      the label or leaving that heading as a card title, recording the first-item offsets in the handoff.

### Phase 3: Convert the Record Book, research, and remaining screens

Complexity: medium (dense Record Book and research templates where a heading sits inside a measured row beside chart
text the roles must not touch)

Risk: medium (a wrapped label breaks a measured row budget in a screen no unit test renders, and only the audit and a
screenshot show which heading reads wrong)

- [x] Convert the heading tags in `record.html`, `record_parts.html`, `record_group.html`, `record_member.html`,
      `record_profile.html`, `research_bet.html`, `research_game.html`, `research_player.html`, `market_eval.html`,
      `analyzer_guide.html`, `docs.html`, `share.html`, `recap.html`, and the sandbox templates to the three roles,
      leaving chart text, prices, lines, and Hit chance untouched.
- [x] Run the audit on the Record Book and research scenarios at all three viewports, fix any row or first-item overrun,
      and screenshot the two families in `paper-turf` and `almanac`.

### Phase 4: Close the contract

Complexity: low (one heading guard over templates and Go class strings, one section-label color guard, and a sentence in
a doc that must not grow)

Risk: low (the guards only fail on new drift, a false positive is a test to fix in the same task, and no rendering
changes in this phase)

- [x] Add the guard that every `<h1>` to `<h4>` opening tag in `web/templates/**` and every heading class string in
      `internal/web/*.go` carries exactly one role unless it holds `sr-only`, fix whatever it finds, and update the
      contract tests that pin a converted heading's exact class string.
- [x] Add the guard that every class list holding `ui-section-label` also holds a `text-*` color utility, so no section
      label can inherit an ink silently, and fix whatever it finds.
- [x] Add the heading-guard sentence to the enforcement section of `docs/concepts/phone-ui.md` in place, keeping the
      file the same length or shorter.
