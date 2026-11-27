# Design System

## Direction

A restrained “editorial instrument panel” for a local professional tool. The reference is Linear's density and clarity, not a generic admin dashboard. One accent colour, paper-like light surfaces, graphite dark surfaces, hairline borders, tabular numbers and deliberate typography.

Avoided: gradients, colorful stat cards, rounded-everything, glassmorphism, emoji icons, decorative illustrations, purple SaaS palettes.

## Tokens

Defined as RGB triplets in `frontend/src/index.css` and exposed to Tailwind.

| Token | Light | Dark | Use |
|---|---|---|---|
| `canvas` | `#f6f5f1` | `#0b0c0e` | app background |
| `surface` | `#ffffff` | `#121417` | cards, sidebar, inputs |
| `elevated` | `#fbfaf7` | `#181a1f` | hover, secondary surfaces |
| `ink` | `#14161b` | `#eae8e3` | primary text |
| `muted` | `#626874` | `#9ea3ad` | body secondary |
| `faint` | `#8f949e` | `#707680` | meta, placeholders |
| `line` | `#e2dfd7` | `#282b32` | borders/hairlines |
| `accent` | `#d34c25` | `#ff6c3e` | primary action/selection |
| `success` | `#1f7a4f` | `#4dba80` | positive |
| `warning` | `#b07010` | `#e6a844` | attention |
| `danger` | `#be3233` | `#f06e6c` | destructive/error |
| `info` | `#2d66a6` | `#6ea1dc` | informational charts |

Accent is the only saturated brand colour. Status colours are functional, not decorative.

## Typography

- UI: **Manrope Variable** (Cyrillic + Latin), bundled locally via Fontsource. Weights 300–700.
- Numerals/code: **IBM Plex Mono** 400/500, used for metrics, IDs, email addresses, timestamps and config.
- Headings tracking `-0.03em`; body 12–13 px; metadata 9.5–11 px.
- Tabular figures are mandatory for KPIs and table numerics.
- No external Google Fonts request.

## Layout

- Sidebar 224 px expanded / 62 px collapsed.
- Top bar 52 px with global command/search input.
- Content max-width 1500 px; 20–28 px horizontal padding.
- Desktop target 1280×720 and above; mobile is supported for reading but not a primary target.
- Tables are dense: 32–40 px rows, sticky headers in long lists, right-aligned numerics.
- Drawers are 560–640 px wide and overlay the content on the right.
- Dialogs use 8 px radius, 1 px border, large soft shadow.
- Vertical rhythm based on 4 px; primary gaps 8/12/16/24.

## Components

Custom primitives in `frontend/src/components/ui.tsx`:

- Button (primary, secondary, ghost, subtle, danger; sm/md/lg/icon)
- Input, Textarea, Field, NativeSelect (native select for reliability)
- Badge, Card, CardHeader/CardContent, Avatar, Progress, Skeleton
- Dialog/Drawer, DropdownMenu, Tooltip, Tabs, Switch, Checkbox
- EmptyState, PageHeader, SectionHeading, Kbd, Pagination

Feature components:

- App shell/sidebar/topbar
- Command palette (cmdk)
- Notification menu
- Contact table/drawer/form
- import wizard
- workflow canvas
- mail three-pane
- charts (Recharts)
- template editor (Tiptap)

## Interaction

- Primary action is the accent button; destructive actions require confirmation and are danger-coloured.
- Hover feedback uses background/border changes, never layout-shifting scale.
- Focus rings are visible, accent-tinted, 2 px with offset.
- Keyboard: Ctrl/Cmd+K command palette, Esc closes dialogs, tab order follows DOM, tables selectable with checkboxes.
- Transitions 150–220 ms; `prefers-reduced-motion` disables animation.
- Loading uses skeletons, not spinners over content.
- Empty states explain what to do next and never show fake data.
- Errors are actionable; raw provider errors are kept short and secondary.

## Themes

- Light: warm paper, white cards, vermilion accent.
- Dark: near-black graphite, elevated charcoal, amber accent.
- System mode follows `prefers-color-scheme`.
- Theme is applied before React renders via CSS class on `html`; persisted in localStorage and profile settings.

## Accessibility

- WCAG AA target: primary text contrast > 4.5:1 in both themes.
- All icon-only buttons have `aria-label`/title.
- Inputs have visible labels (some compound fields use a wrapping `Field`; native form labels are a backlog improvement).
- Dialogs use Radix focus management.
- Colour is never the only status indicator: badges include text and icons.
- Email content is isolated and external media blocked.
- `prefers-reduced-motion` respected.

## Visual QA

Screenshots are stored in `docs/screenshots/` after final assembly. They are generated from an isolated demo database and are not used as runtime data.
