# Montra design system (v2)

One visual language for the web portal and the mobile app. Everything a
screen needs comes from the tokens and shared components below; screens do
not invent colours, radii, shadows or type sizes.

Source of truth:

| | Web | Mobile |
|---|---|---|
| Tokens | `web/src/styles/index.css` (`@theme`) | `mobile/lib/app/theme/app_theme.dart` |
| Shared components | `web/src/shared/components/` | `mobile/lib/core/widgets/` |
| Shell and navigation | `web/src/app/layouts/` | `mobile/lib/app/` |

## Principles

1. **Calm, confident, legible.** Money is the content. Generous space, one
   headline figure per screen, quiet chrome.
2. **Accessible by construction.** Text is at least 4.5:1 on every surface it
   sits on, control borders at least 3:1, focus always visible, touch targets
   at least 44 px (web) / 48 dp (mobile). Status is never colour alone: an
   icon or words always accompany it. Text reflows at 200 % with no sideways
   scrolling. High contrast and reduced motion (OS or account setting) are
   honoured everywhere.
3. **Honest.** No decoration that implies data Montra does not have. No
   paid-plan styling, badges or locks: every feature is free.
4. **One system.** Light, dark and high-contrast themes come from the same
   token names.

## Colour tokens

Semantic names only (the default Tailwind palette is removed on web).

| Token | Light | Dark | Use |
|---|---|---|---|
| `canvas` | `#f4f6f3` | `#0a0f0d` | Page background, sidebar |
| `surface` | `#ffffff` | `#111815` | Cards, dialogs, fields |
| `surface-muted` | `#edf1ec` | `#19231f` | Tiles inside a card, hover, skeletons |
| `line` | `#dfe5de` | `#25322c` | Hairlines, card borders, dividers |
| `line-strong` | `#7a877f` | `#64766c` | Control borders (3:1) |
| `fg` | `#0e1a16` | `#e7efea` | Text |
| `fg-muted` | `#4b5a53` | `#9fb0a7` | Secondary text |
| `accent` / `accent-hover` | `#08775a` / `#066048` | `#4fd1a5` / `#77e0bb` | Primary actions, links, current item |
| `accent-soft` | `#def5ea` | `#0f2e24` | Selected fills, icon chips |
| `on-accent` | `#ffffff` | `#032017` | Text on accent |
| `hero` → `hero-2` | `#0a3b30` → `#0c5a47` | `#0c2f27` → `#0f4a3b` | The hero surface gradient |
| `on-hero` / `on-hero-muted` | `#ffffff` / `#b9d6cb` | `#ffffff` / `#b3d1c5` | Text on the hero surface |
| `highlight` / `on-highlight` | `#c6f16a` / `#10240a` | same | Accent on the hero surface |
| `success`, `warning`, `danger`, `info` (+ `-soft`) | | | Status text/icons and their tinted fills |
| `focus` | `#1f5fd1` | `#8db6ff` | Focus ring |
| `chart-1`, `chart-2`, `chart-context` | | | Chart series (validated for colour-vision deficiency) |

Every pair above was checked with a contrast script when the palette was
chosen. Changing a value means re-checking each pair it takes part in.

## Type

- **Family:** Plus Jakarta Sans (self-hosted, SIL OFL), with Noto Sans
  Devanagari for Hindi. No font is fetched from a third party.
- **Scale (web utility → use):** `text-4xl extrabold` page title (h1, via
  `PageHeader`); `text-lg bold` card title (h2, via `Card`); `text-4xl`/
  `text-5xl extrabold` the hero figure; `text-2xl bold` a stat figure;
  `text-base` body; `text-sm` supporting text; `text-xs bold uppercase
  tracking-[0.08em]` section eyebrow (never for Hindi letter-spacing).
- **Figures:** money renders through `MoneyText` (web) / `MoneyText` (mobile).
  Columns of figures use tabular digits; headline figures (`text-2xl` and up)
  use proportional digits.

## Shape, depth, motion

- **Radius:** `sm` 8, `md` 12 (buttons, fields, menu items), `lg` 16 (tiles),
  `xl` 20, `2xl` 28 (cards, dialogs, hero). Pills (`rounded-full`) for badges,
  tabs and icon buttons.
- **Shadow:** `shadow-card` resting cards; `shadow-raised` hover/primary
  emphasis and the hero; `shadow-overlay` menus, dialogs, toasts.
- **Motion:** 150 ms colour/shadow transitions; nothing moves layout. All of
  it stops under reduced motion.

## Surfaces and patterns

- **Page:** `PageHeader` (title, one-line description, primary action on the
  right), then cards on the canvas with `gap-6`.
- **Card:** `Card` — white, `rounded-2xl`, hairline border, `shadow-card`.
  One idea per card.
- **Tile inside a card:** filled, borderless: `rounded-lg bg-surface-muted
  p-4`. Do not put a bordered box inside a bordered card.
- **Standalone item on the canvas** (a list of goals, cards, groups…): white
  `rounded-2xl border border-line bg-surface p-5 shadow-card`; if the whole
  item is a link, add `hover:shadow-raised` and a transition.
- **Hero surface:** `.hero-surface rounded-2xl p-5 sm:p-7` for the single
  headline figure of a feature's main screen (net worth, total saved, total
  owed…). At most one per screen. Inside it use the normal `text-fg`,
  `text-fg-muted`, `border-line`, `bg-surface-muted` utilities; the class
  re-points those tokens. Never put form fields in a hero.
- **Rows in a list:** `divide-y divide-line`, each row `py-3.5`, a 40 px
  `rounded-full bg-surface-muted` icon chip, title `font-semibold`, meta
  `text-sm text-fg-muted`, the amount right-aligned.
- **Section navigation:** `SubNav` pills. **Status:** `StatusBadge` (icon +
  words). **Progress:** `ProgressMeter` with the value in words beside it.
- **Empty state:** `EmptyState` with an accent-soft icon tile, one sentence
  and one action.
- **Forms:** one column, labels above fields (`TextField`, `Select`,
  `MoneyField`…), primary button first, destructive actions separated and
  confirmed.

## Shell

- **Desktop (≥ 768 px):** sidebar on the canvas; the current page is a raised
  white pill with a bar at the start edge, bold text and an accent icon.
- **Phone:** translucent top bar and a bottom tab bar; the current tab's icon
  sits in an outlined accent pill and its label is bold.
- **Public and sign-in pages:** soft brand backdrop (`.brand-backdrop`); the
  sign-in card sits beside a hero brand panel on wide screens.

## Mobile mapping

The Flutter theme uses the same palette and type: `ColorScheme` built from
the tokens above, Plus Jakarta Sans bundled as an asset, cards at radius 20,
fields and buttons at radius 14, a pill indicator in the navigation bar, and
`HeroSurface` (`mobile/lib/core/widgets/hero_surface.dart`) for the headline
figure.
