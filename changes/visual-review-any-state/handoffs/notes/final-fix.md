## Commit

fix(review): resolve any persona group and layout review

The review command now reads each persona's group scopes from the sandbox info route so every persona and group can be opened and a persona-only review uses its own default group. Route and fixture reviews collect the layout block, the info reader is shared in the harness, and the docs, tests, and template-change record now match the shipped catalog and rules.
