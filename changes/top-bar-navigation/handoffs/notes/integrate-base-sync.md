## Commit

fix(layout): keep app header marker and site header class

The base branch moved the layout header to the shared `ui-site-header` class while this run added the `data-app-header` marker and the back-only header condition. Keeping both preserves the base's theme styling and the trail script's header hook.
