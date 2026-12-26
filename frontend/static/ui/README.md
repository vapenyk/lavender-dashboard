# Lavender UI kit

Copy `ui.css` and `ui.js` into your static directory and serve them over HTTP. Link the stylesheet and load the module to register `<ui-tabs>` and `<ui-dialog>`:

```html
<link rel="stylesheet" href="./ui.css">
<script type="module" src="./ui.js"></script>
```

Put `.ui` on the document root, body, or a containing element. Set `data-theme="light"` or `data-theme="dark"` on `<html>` to override the system preference. Use `--ui-canvas` for the page, `--ui-surface` for modules and `--ui-subtle` for quiet control states. Use `--ui-border` on structural dividers and `--ui-control-border` on inputs. `--ui-accent` is for text and focus; use `--ui-accent-fill` with `--ui-on-accent` for filled actions.

- Inside `.ui-page-heading`, group the `h1` and optional subtitle `p` in a `div`. Put actions in a sibling `.ui-button-row`. Use `.ui-section-heading` for an `h2` and optional actions.
- Use `.ui-toolbar` to group labeled controls and `.ui-field` on each label/control wrapper. Add `.ui-field--grow` to a field such as search that should take the remaining width.
- Use `.ui-surface` for modules whose rows or sections provide their own padding. `.ui-panel` supplies a padded surface. Use `.ui-empty` for empty-state content, `.ui-notice` for messages, and `.ui-meta` or `.ui-overline` for secondary labels. Use `.ui-facts` on a `dl` with one `dt` and one `dd` per row, optionally wrapped in a `div`.
- Use `.ui-button` on native buttons, with optional `--primary`, `--quiet`, or `--icon` modifiers (for example, `.ui-button--primary`). Toggle buttons with `aria-pressed="true"` gain an underline. Use `.ui-input` on native controls. `.ui-badge`, `.ui-status`, and `.ui-notice` accept `data-tone="good"`, `"warning"`, `"danger"`, or `"accent"`; include a text label.
- In `<ui-tabs selected="overview">`, group native `<button type="button" data-tab="overview">` controls under a labeled `[data-tab-list]` and match them to `[data-panel="overview"]` elements. If no initial selection is given, the first enabled tab opens. Call `tabs.select(value, { focus: true })` to select and focus a tab from code. Listen for `ui-tab-change` to receive `event.detail.value` when the selection changes.
- For tabs that join a surface, add `.ui-tab-list` to `[data-tab-list]` and place the `.ui-surface` or `.ui-panel` immediately after it without a gap. For page navigation, `.ui-tab-list` also supports direct links with `aria-current="page"` on the active link.
- Put a native `<dialog aria-labelledby="…">` directly inside `<ui-dialog>`. Call `dialogWrapper.show(trigger)` from the trigger handler. Use `autofocus` to choose initial focus and `[data-close]` or a native `<form method="dialog">` for dismissal. Add `data-sheet` to the wrapper for a responsive drawer.
- Copy `icons.svg` if you need the stock icons. Reference symbols such as `search`, `refresh`, `close`, `more`, and `external` with `<svg class="ui-icon" aria-hidden="true" focusable="false"><use href="./icons.svg#search"></use></svg>`. The icon takes its color from the element around it; put the accessible name on its button or link.

Serve `example.html`, `example.css`, and `example.js` alongside the kit for a working demo. The example loads its scripts and styles from same-origin files.
