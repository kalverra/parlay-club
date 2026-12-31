## Commit

fix(css): port leg-link styles into split sheets

Main split `web/tailwind/input.css` into per-component stylesheets while the run worked, so the leg-link and
`.lint-note` rules had to move into `components/slip-notes.css` and `components/semantic.css` instead of the retired
monolith. The compiled `web/static/app.css` is rebuilt from those sources, which clears its conflict and keeps the
import order the sheets rely on. The harness ADR's mermaid line is split so the run's markdown check passes.
