# Small-screen fit: keep the Pokédex inside one phone screen

Status: proposal, ready for implementation. Reviewed 2026-12-17 against `main` at 3ef7d67 (#197).

Mockups and before/after captures: [PokeDB small-screen fit: review and mockups](https://claude.ai/artifact/2x4oV71aJRVRQV376KcufV)
(private Claude design canvas: overview, the 360×640 hero comparison, every view, other sizes, change list).

## Goal

Below the `md` screen (`(min-width: 768px) and (min-height: 501px)`), the page and the Pokédex chassis never scroll.
The whole interface fits inside `100dvh`, so the browser bars count. Only the inside of the two screens may
scroll, as on desktop. The desktop layout does not change: every `md:` value stays as it is.

Target sizes, all of which must fit: 360×640, 375×667, 390×844, 430×932 in portrait; 667×375, 844×390 in
landscape. This covers every page: Pokémon (Stats, Evolution, Filter form, Filter results), Types, Evolutions,
Moves and Newsletter, in light and dark mode.

This reverses the "mobile page grows and scrolls" decision from #184.

## Acceptance check

[`small-screen-fit/measure.mjs`](small-screen-fit/measure.mjs) opens every view at every target size in
Playwright. It measures `document.scrollingElement.scrollHeight` against `innerHeight`, horizontal overflow, and
whether any Pokédex part ends outside the viewport. It exits 1 if any of those fails. Run it from `frontend/`
with the API on :8080 and `npm run dev` on :5173:

```bash
node ../docs/ui/small-screen-fit/measure.mjs --check
```

```bash
node ../docs/ui/small-screen-fit/measure.mjs --webkit
```

`--webkit` adds iOS runs. Without `--check` it also saves screenshots. Results go to `$TMPDIR/pokedb-small-screen`.
To preview a change before editing classes, inject CSS:
`--inject ../docs/ui/small-screen-fit/proposed.css --inject-js ../docs/ui/small-screen-fit/proposed.js --tag proposed`.
[`proposed.css`](small-screen-fit/proposed.css) is the whole proposal as CSS overrides, commented by change ID.
It only applies to pages that render the mobile clamshell, and it is a verification aid, not the implementation.

Done means: `--check` and `--webkit` both exit 0, the desktop screenshots at 1280×800 and 1440×900 are
unchanged, and the Vitest tests below pass.

## Today

Page overflow in px, light mode. Dark mode is identical, and WebKit matches Chromium.

| View                     | 360×640 | 375×667 | 390×844 | 430×932 | 667×375 | 844×390 |
|--------------------------|--------:|--------:|--------:|--------:|--------:|--------:|
| Pokémon Stats            |     537 |     510 |     333 |     245 |     424 |     345 |
| Evolution #133 (Eevee)   |     584 |     557 |     380 |     292 |     493 |     478 |
| Filter form              |     537 |     510 |     333 |     245 |     280 |     265 |
| Filter results           |     677 |     650 |     473 |     385 |     554 |     539 |
| Types                    |     788 |     761 |     584 |     556 |     647 |     632 |
| Evolutions / Moves       |     488 |     461 |     284 |     196 |      76 |      13 |
| Newsletter               |     457 |     430 |     253 |     152 |     206 |     175 |

Below 640px wide the Pokémon page is 1177px tall whatever the phone's height, because every part has a fixed
height. At 360×640 the chrome outside the two screen viewports costs about 472px.

![Pokémon Stats at 360×640 today, full length](small-screen-fit/now-stats-360x640.png)
![Pokémon Stats at 360×640 with the proposal applied](small-screen-fit/proposed-stats-360x640.png)

## Findings

| ID  | Severity | Finding                                                                                                                                                                                   | Changes            |
|-----|----------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|--------------------|
| F1  | Blocker  | The page and chassis scroll at every phone size. `Layout.tsx` only caps the height at `md`, and the clamshell lids are `display: contents`.                                              | C1, C2, C3         |
| F2  | Blocker  | The screens have fixed minimum heights: the left housing is `min-h-80 sm:min-h-96`, the right screen `min-h-[27rem]` (432px). The right screen only scrolls at `md`.                   | C4                 |
| F3  | Blocker  | The hardware controls are 144px, and the view strip another 60px. They repeat swipe, thumbnails and the sprite tap, are dead on Newsletter, Evolutions and Moves, and the D-pad is clipped in landscape. | C6, C7, C8 |
| F4  | Blocker  | Light-mode text is unreadable on Newsletter (1.0–1.2:1) and Types (1.3:1): `text-sky-50`, `text-white` and `text-sky-200/300` have no `dark:` variants. Desktop light mode too.           | C12                |
| F5  | Major    | Decoration costs about 90px: mobile status dots 20, hinge 20, chin Pokéball 35.                                                                                                       | C5                 |
| F6  | Major    | Tap targets under 44px: Types tabs 28px, Types mini pills 28×12, Prev/Next 26px, Filter and Newsletter fields 30–38px, variety arrows 38px, type rows 34px.                           | C9, C10, C13, C15  |
| F7  | Major    | Once the screens flex, the sprite gets little height at 360×640, because the name row and type badges wrap.                                                                         | C13, C14           |
| F8  | Major    | In landscape the "Evolution" label overflows its pill, and the icon sits outside it.                                                                                               | C10                |
| F9  | Major    | Evolutions and Moves show four tab buttons with no `onClick`, and Previous/Next buttons that do nothing.                                                                               | C9                 |
| F10 | Minor    | The on-screen keyboard (390×360) matches `short` and flips the page to the side-by-side layout. With the proposal it stays usable, so keep that behaviour.                                     | –                  |
| F11 | Minor    | Scrollable screens become focus stops with no name.                                                                                                                                    | C4                 |
| F12 | Minor    | 13 classes do nothing because Tailwind 3.4 doesn't generate them: `h-4.5`, `sm:w-18`, `sm:h-5.5`, `md:h-9.5`, `md:h-8.5`, `!h-4.5`, `border-b-3`, `active:border-b-1`, `py-0.2`, `active:scale-98`, `hover:scale-102`, `bg-radial`, `md:h-18`. **Don't "fix" them**, or desktop sizes change. | – |
| F13 | Minor    | Light-mode contrast on the type list is low: 3.7:1 for text, 3.2:1 for badges.                                                                                                       | C12                |
| F14 | Minor    | Inner scroll areas need `overscroll-contain`, or they trigger pull-to-refresh and rubber-banding.                                                                                     | C4                 |
| F15 | Bug      | `?pokemonId=` is ignored on load (`usePokemon.ts`), so deep links open the page's first Pokémon. Outside this brief: fix it separately.                                                     | –                  |

## Height budget (measured with the proposal applied)

| Part                         | 360×640 | 390×844 | 667×375 (each half)          |
|------------------------------|--------:|--------:|------------------------------|
| Layout padding + antenna     |      10 |  74 (these three together) | 14              |
| Chassis border + padding     |      16 |   ↑     | 24                           |
| Header (with status LCD)     |      48 |   ↑     | 48                           |
| Sprite screen                |     151 |     221 | 225 (left half)              |
| Navigator ‹ thumbnails ›     |      56 |      56 | 56 (left half)               |
| Hinge                        |      10 |      10 | hidden                       |
| Info screen                  |     281 |     386 | 233 (right half)             |
| View strip                   |      52 |      52 | 52 (right half)              |
| Chin                         |       0 |      27 | 0                            |
| Gaps                         |      16 |      18 | 4 per half                   |
| **Total**                    | **640** | **844** | **375**                      |

At 390×844 the Stats card fits in the info screen with nothing to scroll.

## Changes

Each change lists the file, today's classes and the proposed classes. "Desktop" says why the `md` layout is
unaffected. **Verified** means it was injected and measured at all six sizes in light and dark mode. **Mocked**
means its size was checked with a stand-in. **Untested** means it was not tried.

### C1: page is exactly one viewport tall · `components/layout/Layout.tsx` · verified

- Outer div:
  - Today: `w-full min-h-screen min-h-[100dvh] md:min-h-[580px] md:h-screen md:max-h-screen md:overflow-y-auto`
  - Proposed: `w-full h-[100dvh] overflow-y-hidden md:h-screen md:min-h-[580px] md:max-h-screen md:overflow-y-auto`
- Inner div: replace `min-h-screen min-h-[100dvh]` with `h-full`. Keep the rest.
- `<main>`:
  - Today: `w-full flex-grow flex items-center justify-center md:h-full md:min-h-0 …`
  - Proposed: `w-full flex-grow flex items-stretch md:items-center justify-center min-h-0 md:h-full md:max-h-full md:overflow-hidden`
- Update the comment ("Below md the page grows with its content and scrolls").
- Desktop: the `md:` values are unchanged.

### C2: Pokédex root and chassis fill the height · `components/ui/pokedex/Pokedex.tsx` · verified

- Root:
  - Today: `relative w-full md:h-full … justify-center … md:min-h-0`
  - Proposed: `relative w-full h-full min-h-0 max-w-full flex flex-col justify-start md:justify-center items-center mx-auto px-0.5 sm:px-1 md:max-h-full`
- Chassis: replace `md:h-full flex-grow md:min-h-0` with `flex-grow basis-0 min-h-0 md:basis-auto md:h-full`.

### C3: the clamshell lids become real flex columns · `Pokedex.tsx` (mobile branch only) · verified

- Clamshell container: `md:hidden flex flex-col short:flex-row gap-1 short:gap-2 w-full flex-1 min-h-0 justify-start`
- `clamshell-upper`:
  - Today: `contents short:flex …`
  - Proposed: `flex flex-col gap-1 min-h-0 min-w-0 basis-0 grow-[2] short:grow`
- `clamshell-lower`:
  - Today: `contents short:flex short:flex-col-reverse short:justify-end …`
  - Proposed: `flex flex-col gap-1 min-h-0 min-w-0 basis-0 grow-[3] short:grow`
- The lower lid is no longer reversed: the info screen sits above its view strip in landscape too, as in portrait.

### C4: screens flex and scroll inside · `components/ui/pokedex/PokedexScreens.tsx` · verified

Saves 200–260px.

- `LeftScreenContainer`:
  - Container: `h-full` becomes `h-auto md:h-full`.
  - Housing: drop `min-h-80 sm:min-h-96 short:min-h-[220px] md:min-h-0` for `min-h-0`.
  - Housing padding: `p-1.5 sm:p-2 md:p-3` becomes `p-1 short:p-1 sm:p-2 md:p-3`.
- `RightScreenContainer`:
  - Today: `min-h-[27rem] short:min-h-0 md:min-h-0 … md:overflow-y-auto`
  - Proposed: `min-h-0 … overflow-y-auto overscroll-contain`
- Add `overscroll-contain` to the left inner viewport too.
- Both screens get `role="region"` and an `aria-label`, for example "Pokémon summary" and "Details" (F11).

### C5: decoration · `PokedexScreens.tsx`, `Pokedex.tsx`, `tailwind.config.js` · verified

Saves 65px under 800px tall.

- Delete the mobile status-dot div in `LeftScreenContainer`.
- Hinge:
  - Wrapper: `my-0.5 sm:my-1` becomes `my-0`.
  - Bar: `h-4 sm:h-5` becomes `h-2.5`.
  - End caps: `h-1.5`.
- Chin: `md:hidden mt-1 pt-1 pb-0.5 flex` becomes `hidden tall:flex mt-0.5 pt-0.5`. Add to `tailwind.config.js`
  under `theme.extend.screens`: `'tall': {raw: '(min-height: 800px)'}`.
- Mobile header: remove the LED trio (C7 takes its place).
- Keep the antenna: it costs 2px.

### C6: no hardware controls in the mobile clamshell · `Pokedex.tsx` · verified

Saves 148px.

- Drop `{leftControls}` from `clamshell-lower`. Desktop still renders it in the left panel.
- Every action it offered is still on screen:
  - D-pad left/right: swipe, the thumbnails, and C8's arrows.
  - D-pad up/down: C8's arrows roll over pages.
  - Audio: tap the sprite.
  - Status: C7.
- Update the tests that expect the mobile D-pad (see Tests).

### C7: status LCD in the mobile header · `Pokedex.tsx` · mocked

- Header row: `[refresh][LCD flex-1][newsletter][theme]` with `gap-2`.
- Read the text from the element `Pokedex` already finds:
  `const statusText = (leftControls?.props as LeftHardwareControlsProps | undefined)?.statusText;`
- Render the LCD only when there is `statusText`. At 360px it gets about 140px, which fits "#006 CHARIZARD".
- Markup:

```tsx
<div role="status" aria-label={`Status: ${statusText}`}
     className="flex-1 min-w-0 max-w-44 h-7 px-2 rounded-lg border-2 border-emerald-800 dark:border-emerald-950 bg-gradient-to-b from-emerald-400 to-emerald-500 dark:from-emerald-500 dark:to-emerald-600 shadow-inner flex items-center justify-center">
    <span className="font-mono font-bold text-xs text-slate-950 tracking-wider truncate">{statusText}</span>
</div>
```

On desktop the status stays in `LeftHardwareControls`. Render only one `role="status"` per layout.

### C8: one navigator row `[‹][thumbnails][›]` · `PokemonPage.tsx`, `PokemonList.tsx`, `PokemonListItem.tsx`, `TabButton.tsx` · mocked

Saves 16px. The navigator goes from 72px to 56px.

- Inside `Pokedex.TabButtons`, wrap `PokemonList` (`className="min-w-0 flex-1"`) between two buttons:
  - Classes: `md:hidden shrink-0 w-11 h-11 rounded-lg bg-gradient-to-b from-slate-600 to-slate-800 border border-slate-500/80 text-slate-100 flex items-center justify-center focus:outline-none focus-visible:ring-2 focus-visible:ring-amber-400 disabled:opacity-40`
  - Icons: `ChevronLeftIcon` / `ChevronRightIcon`, `w-6 h-6`.
  - `aria-label`: "Previous Pokémon" / "Next Pokémon".
  - `onClick`: `handlePrevPokemon` / `handleNextPokemon`. These already roll over pages.
- `TabButtonContainer`: `p-1 sm:p-1.5 md:p-2` becomes `p-0.5 short:p-0.5 sm:p-1.5 md:p-2`. The inner div gets `gap-1 min-w-0`.
- `PokemonListItem`: `w-14 h-14` becomes `w-11 h-11`, keeping the `md:` sizes.
- `PokemonList`: `p-0.5 sm:p-1` becomes `p-0.5 short:p-0.5 sm:p-1`.

### C9: Types tabs, and dead rows on Evolutions and Moves · `TabButton.tsx`, `TypesPage.tsx`, `EvolutionsPage.tsx`, `MovesPage.tsx` · tabs verified

The tabs were squished because each `TabButton` is a `w-full` flex item with no `min-w-0` and no gap. A nowrap
label pushes it past a third, and the selected tab's `scale-105` spills it further. The fix is equal thirds in a grid.

- `TabButtonContainer`: give the inner `tab-button-mobile-touch-bar` div a `layout` prop, or a class from the page.
  On Types it becomes `grid grid-cols-3 gap-1.5 md:flex md:gap-0`. The Pokémon navigator (C8) keeps its flex row.
- `TabButton`:
  - Height: `h-7 w-full sm:h-8 md:h-8.5 lg:h-9` becomes `h-11 w-full min-w-0 md:h-8 lg:h-9`. `md:h-8` keeps today's real 32px desktop height, because `md:h-8.5` is dead.
  - Layout: `flex items-center justify-center gap-1.5 px-1.5 short:gap-1 short:px-1 md:gap-0 md:p-1`.
  - Icon wrapper: `w-5 h-5 shrink-0 md:w-full md:h-full`.
  - New optional `shortLabel` prop, rendered below md as `<span className="md:hidden min-w-0 truncate font-mono font-bold text-xs">{shortLabel}</span>`. Types passes Summary, Matchups and Matrix. `aria-label` and `title` keep the long names.
  - Selected state: `scale-105` becomes `md:scale-105`. Keep the amber ring.
- Measured at all six sizes in light and dark: each tab is a 44px-tall third (95px wide in 667×375 landscape,
  103px at 360×640, 126px at 430×932), inside the bar, with no truncated label.
- `EvolutionsPage` and `MovesPage`: `<Pokedex.TabButtons className="hidden md:flex">`, and add `disabled` to the Previous/Next buttons.
- `DualPillVents`: add `short:hidden` on Types, Evolutions, Moves and Newsletter.

### C10: view strip · `KeyboardButton.tsx`, `PokemonPage.tsx` · partly verified

Saves 8px: the strip goes from 60px to 52px.

- `KeyboardButtonContainer`: `p-1.5 sm:p-2` becomes `p-0.5 short:p-0.5 sm:p-2`.
- `KeyboardButton`: add `min-h-11 md:min-h-0`.
- `PokemonPage`:
  - `TAB_LABEL_CLASSES` gets `short:text-xs short:ml-1 short:tracking-tight`.
  - The icon size gets `short:w-4 short:h-4`.
  - This fixes F8, but hasn't been verified yet.

### C11: landscape · verified

Comes from C3 and C6: two equal halves, `[sprite screen + navigator] | [info screen + view strip]`.

### C12: light-mode text · `NewsletterPage.tsx`, `newsletter/SubscribeForm.tsx`, `moveTypes/TypesSummary.tsx`, `TypeDetails.tsx`, `TypesChart.tsx` · verified

| Today                      | Proposed                               |
|----------------------------|----------------------------------------|
| `text-sky-50`              | `text-slate-900 dark:text-sky-50`      |
| `text-white` (headings)    | `text-slate-900 dark:text-white`       |
| `text-sky-200`             | `text-sky-800 dark:text-sky-200`       |
| `text-sky-300`             | `text-sky-800 dark:text-sky-300`       |
| `text-sky-200/70`, `/80`   | `text-sky-800 dark:text-sky-200/80`    |

Leave the text on coloured chips alone (elements that carry their own `bg-*`). This also fixes desktop light mode,
which is intended. Change F13's type-list badges at the same time.

### C13: compact summary header · `pokemon/PokemonSummary.tsx` · verified

Saves about 30px.

- `h1`: `text-xl sm:text-2xl md:text-3xl` becomes `text-lg sm:text-2xl md:text-3xl`.
- `#id`: `text-base sm:text-lg` becomes `text-sm sm:text-lg`.
- Badge group: `gap-2 sm:gap-3` becomes `gap-x-1.5 gap-y-1 sm:gap-3`. Keep `flex-wrap`, because `nowrap` clipped "FLYING" in landscape.
- Header row: `pb-1.5 mb-1` becomes `pb-1 mb-0.5 md:pb-1.5 md:mb-1`.
- Badge images: `h-5 short:h-5 sm:h-6`.
- Variety arrows: `p-2` becomes `w-11 h-11 flex items-center justify-center md:w-auto md:h-auto md:p-2`.

### C14: facts on one row · `pokemon/PokemonDetails.tsx` · verified

Saves about 60px at 360px.

- Chip row: `flex flex-wrap md:flex-nowrap` becomes `flex flex-nowrap overflow-x-auto [scrollbar-width:none] md:overflow-x-visible`.
- Chips: `text-sm md:text-xs` becomes `text-xs whitespace-nowrap shrink-0`.

### C15: 44px form controls · `FilterForm.tsx`, `SubscribeForm.tsx`, `TypeListItem.tsx` · verified

Add `min-h-11 md:min-h-0` to:

- the Filter input, select, Apply, Reset and Cancel buttons;
- the Newsletter input and Subscribe button;
- `TypeListItem`;
- the Prev/Next buttons on Types and in the filter results.

### C16: Filter actions on one row · `pokemon/FilterForm.tsx` · untested

`grid grid-cols-[2fr_1fr_1fr] md:grid-cols-2`, with Apply `md:col-span-2`. Saves about 48px, so Reset and Cancel no
longer sit below the screen's fold at 360×640.

### C17: optional · untested

- A speaker hint on the sprite (it plays the cry): `<SpeakerWaveIcon aria-hidden className="absolute bottom-1 right-1 w-4 h-4 md:hidden …"/>` inside the cry button.
- A bottom fade on screens that scroll.

## Tests

- `components/ui/pokedex/tests/Pokedex.test.tsx` checks today's mobile behaviour. Rewrite these tests for the new one:
  - "should let the right screen grow with its content on mobile instead of scrolling inside it": the right screen
    now scrolls inside at 375×812.
  - "should keep the left housing at its fixed mobile height with short content": the housing now flexes.
- Update the tests in `Pokedex.test.tsx` and `PokemonPage.test.tsx` that expect the D-pad on mobile (C6).
- Add a no-overflow test per target size. Render the page inside `Layout` with MSW data, then for each size:

```tsx
await page.viewport(w, h);
const root = document.scrollingElement!;
expect(root.scrollHeight).toBeLessThanOrEqual(window.innerHeight);
expect(root.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
```

  Restore the original viewport afterwards, as the existing tests do. Cover `PokemonPage`, `TypesPage`,
  `NewsletterPage` and `EvolutionsPage`.
- Add tests for C8: the navigator arrows call previous and next, and roll over pages.

## Suggested order: three stacked PRs

1. **Fit**: C1–C6, C11, C15, and the no-overflow tests. Every view fits.
2. **Controls**: C7–C10, C13, C14, C16. Header LCD, navigator, tabs and the compact summary.
3. **Light-mode contrast**: C12. Independent of the others; it also fixes desktop.

Every UI PR includes before and after screenshots, uploaded to the `pr-screenshots` branch.

## Not verified yet

- C7 and C8 were mocks: the LCD was a cloned element and the arrows were pseudo-elements. Their size is
  verified, but not their markup or behaviour.
- C10's `short:` label fix, C16 and C17.
- Desktop safety of the real class edits. The injection never touched desktop, so this rests on the `md:`
  overrides. Diff desktop screenshots after each PR.
- Real iOS and Android browser bars, and a real on-screen keyboard. The keyboard was simulated as 390×360.
