# Lavender UI kit

Copy `ui.css` and `ui.js` into your static directory and serve them over HTTP. Link the stylesheet and load the module to register `<ui-tabs>` and `<ui-dialog>`:

```html
<link rel="stylesheet" href="./ui.css">
<script type="module" src="./ui.js"></script>
```

Put `.ui` on the body or a containing element. Set `data-theme="light"` or `data-theme="dark"` on `<html>` to override the system preference. Override tokens on the `.ui` container in your own stylesheet: `--ui-canvas`, `--ui-surface`, `--ui-subtle`, `--ui-text`, `--ui-muted`, `--ui-border`, `--ui-accent`, `--ui-accent-soft`, `--ui-radius`, `--ui-good`, `--ui-warning`, and `--ui-danger`.

- Use `.ui-button` on native buttons, with optional `--primary`, `--quiet`, or `--icon` modifiers (for example, `.ui-button--primary`). Use `.ui-input` on native controls. `.ui-badge` and `.ui-status` accept `data-tone="good"`, `"warning"`, `"danger"`, or `"accent"`; include a text label.
- In `<ui-tabs selected="overview">`, group native `<button type="button" data-tab="overview">` controls under a labeled `[data-tab-list]` and match them to `[data-panel="overview"]` elements. If no initial selection is given, the first enabled tab opens. Call `tabs.select(value, { focus: true })` to select and focus a tab from code. Listen for `ui-tab-change` to receive `event.detail.value` when the selection changes.
- Put a native `<dialog aria-labelledby="…">` directly inside `<ui-dialog>`. Call `dialogWrapper.show(trigger)` from the trigger handler. Use `autofocus` to choose initial focus and `[data-close]` or a native `<form method="dialog">` for dismissal. Add `data-sheet` to the wrapper for a responsive drawer.

Serve `example.html`, `example.css`, and `example.js` alongside the kit for a working demo. The example loads its scripts and styles from same-origin files.
