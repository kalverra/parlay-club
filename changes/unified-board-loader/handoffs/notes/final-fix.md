## Commit

fix(research): Reuse shared board loader

Route bet research through the configured board loader and attach the shared loader in the research handler fallback so no call site bypasses the unified seam.
