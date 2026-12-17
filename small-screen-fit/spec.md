# Small-screen fit: keep the Pokédex inside one phone screen

Status: proposal, ready for implementation. Reviewed 2026-12-17 against `main` at 3ef7d67 (#197).

Mockups and before/after captures: [PokeDB small-screen fit: review and mockups](https://claude.ai/artifact/2x4oV71aJRVRQV376KcufV)
(private Claude design canvas: overview, the 360×640 hero comparison, every view, other sizes, change list).

## Goal

At every viewport size, the page and the Pokédex chassis never scroll. The whole interface fits inside `100dvh`, so
the browser bars count. Only the inside of the two screens may scroll.

- **Below the `md` screen** (`(min-width: 768px) and (min-height: 501px)`): C1–C17, C23 and C24 make the clamshell fit.
- **At `md` and up:** the desktop layout already fits from 580px tall. Its look there must not change, and
  screenshots stay pixel-identical. The one intended exception is C25, which fixes a clipped D-pad at 768–839px wide.
- **On desktops 501–579px tall** (the new `squat` screen): C18–C22 shrink decoration and controls, so the screens keep
  roughly the size they have at 580px.

Target sizes, all of which must fit:

- Phones, portrait: 320×568, 360×640, 375×667, 390×844, 430×932.
- Phones, landscape: 667×375, 844×390.
- Desktop and tablet (`md`): 768×501, 800×560, 1024×600, 1280×720, 1280×800, 1440×900, 1920×1080.

This covers every page: Pokémon (Stats, Evolution, Filter form, Filter results), Types, Evolutions, Moves and
Newsletter, in light and dark mode. The on-screen-keyboard stand-in (390×360, Newsletter with the email field
focused) is measured too, but isn't part of acceptance: it must keep flipping to the `short` layout (F10).

This reverses the "mobile page grows and scrolls" decision from #184, and removes the desktop's 580px floor.

## Acceptance check

[`small-screen-fit/measure.mjs`](small-screen-fit/measure.mjs) opens every view at every target size in
Playwright. It exits 1 if any of these fails:

- `document.scrollingElement.scrollHeight` is taller than `innerHeight`;
- the page overflows horizontally;
- an element outside the two screens scrolls vertically, such as Layout's own divs;
- a Pokédex part ends outside the viewport, or outside an ancestor that clips it.

`--desktop-only` and `--phone-only` limit the sizes, and `--viewports` takes any `WxH`. Run it from `frontend/`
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

Done means:

- `--check` and `--webkit` both exit 0.
- The desktop screenshots at 1024×600, 1280×720, 1280×800, 1440×900 and 1920×1080 are byte-identical before and
  after, for every view in light and dark mode.
- The Vitest tests below pass.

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

The new sizes: at 320×568 every view overflows by 560–912px. Desktops 501–579px tall scroll by exactly
`580 − height` (79px at 768×501, 20px at 800×560) in every view. From 580px tall and up, no view scrolls and nothing
is clipped.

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
| D1  | Blocker  | Desktops 501–579px tall scroll by `580 − height`. `md:min-h-[580px]` on both `Layout.tsx` divs beats `md:h-screen md:max-h-screen`.                                                   | C1                 |
| D2  | Major    | Both Layout divs are `md:overflow-y-auto`, so the layout can become a page scroller of its own even when `document` doesn't scroll.                                                     | C1                 |
| D3  | Major    | With C1 alone, short desktops fit but the screens shrink: at 768×501 the sprite viewport is 197px and the info screen 240px.                                                          | C18–C22            |
| D4  | Major    | At 320×568 the Types tabs truncate to "Summa…" and "Match…".                                                                                                                          | C23                |
| D5  | Minor    | At 320×568 the status LCD has about 96px, and "#001 BULBASAUR" needs about 109.                                                                                                       | C24                |
| D7  | Minor    | Below about 840px wide, the desktop D-pad's right arm is clipped by the left panel's `overflow-hidden` at every height (768×1024 included).                                          | C21, C25           |
| D8  | Minor    | At 768px wide the Types list truncates "Fighting" and "Electric". Not addressed here.                                                                                                 | –                  |
| D9  | Info     | Tailwind 3.4 emits `.h-dvh` before `.h-screen`, so `h-screen h-dvh` resolves to `100vh`. Use `h-dvh` alone.                                                                            | C1                 |
| D10 | Info     | `max-*` variants aren't generated, because `md` is a raw screen. Narrow and short-desktop rules need their own raw screens.                                                            | C18, C23, C25      |
| D11 | Info     | Windows under 768px wide but over 500px tall in landscape (700×520) get the portrait clamshell, with an 82–90px sprite screen. It fits. Not addressed here.                           | –                  |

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

### C1: page is exactly one viewport tall, at every size · `components/layout/Layout.tsx` · verified

- Outer div:
  - Today: `w-full min-h-screen min-h-[100dvh] md:min-h-[580px] md:h-screen md:max-h-screen md:overflow-y-auto`
  - Proposed: `w-full h-dvh overflow-hidden`
- Inner div:
  - Replace `min-h-screen min-h-[100dvh] md:min-h-[580px] md:h-screen md:max-h-screen` with `h-full`.
  - Drop `md:overflow-y-auto`.
  - Keep the rest.
- `<main>`:
  - Today: `w-full flex-grow flex items-center justify-center md:h-full md:min-h-0 …`
  - Proposed: `w-full flex-grow flex items-stretch md:items-center justify-center min-h-0 md:h-full md:max-h-full md:overflow-hidden`
- Use `h-dvh` alone (D9).
- Update the comment: the page never scrolls at any size, and only the screens scroll.
- Update `components/layout/tests/Layout.test.tsx` (lines 87–96), which asserts the removed classes. Assert `h-dvh`
  and `overflow-hidden` on the outer div, and `h-full` on the inner one.
- Desktop:
  - The 580px floor and both `md:overflow-y-auto` go.
  - From 580px tall nothing scrolled before, so the render is unchanged: 100 of 100 screenshots are byte-identical
    from 1024×600 to 1920×1080.
  - Under 580px tall, the frame now fits the window, and C18–C22 give the screens their room back.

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

Changes C18–C25 cover the sizes added later: desktops under 580px tall, phones under 360px wide, and narrow desktops. They come from a second review on 2026-12-17. **Verified** there means injected and measured at all 14 sizes in light and dark mode, with the pixel diff at 580px and taller. The real Tailwind output for each new `squat:` and `narrow:` class was checked with the Tailwind CLI: every class is generated, and the new screens' media blocks come after `md:` and `lg:`.

### C18: a `squat` screen for short desktops · `tailwind.config.js` · verified

Add under `theme.extend.screens`, after `short`:

```js
// The two-screen desktop Pokédex in a window under 580px tall: shrink decoration so the screens keep their size.
// Nothing styled with it applies at 580px and up, so the desktop look there is unchanged.
'squat': {raw: '(min-width: 768px) and (min-height: 501px) and (max-height: 579px)'},
```

- Why 579: today's frame was designed for the 580px floor and never scrolls from 580 up, and the look at 580+ must
  not change. A 640px threshold would change 1024×600, a common netbook and tablet size.
- Keep it in `extend` so it sorts after `md`/`lg`; verified in the generated CSS.
- Desktop: only active at 501–579px tall.

### C19: compact desktop header on short desktops · `components/ui/pokedex/Pokedex.tsx` (desktop header) · verified

Saves 22px: the header goes from 44 to 28px, and the gap under it from 10 to 4px.

- Header row: `hidden md:flex items-center justify-between w-full mb-2 md:mb-2.5 px-1 shrink-0` gets `squat:mb-1`.
- Blue sensor lens: `relative w-11 h-11 lg:w-12 lg:h-12 … p-1 …` gets `squat:w-7 squat:h-7 squat:p-0.5`.
  The refresh, newsletter and theme buttons are already 28px tall at `md`, so the row is 28px.
- Desktop at 580px+: unchanged (`squat` only).

### C20: sprite-screen housing drops its top decoration row on short desktops · `PokedexScreens.tsx` (`LeftScreenContainer`) · verified

Saves 24px.

- Top two-red-dots row: `hidden md:flex justify-center items-center gap-4 pb-1.5 shrink-0` gets `squat:hidden`.
  **This removes decoration**: the two red dots above the sprite screen disappear on desktops under 580px tall.
  The SIGNAL row below the screen stays.
- Housing padding: `p-1.5 sm:p-2 md:p-3` gets `squat:p-2`.
- Desktop at 580px+: unchanged.

### C21: smaller D-pad on short desktops · `LeftHardwareControls.tsx` (`DPad`) · verified

Saves 24px: the hardware controls go from 116 to 92px.

- D-pad grid: `relative grid grid-cols-3 grid-rows-3 w-[132px] h-[132px] md:w-24 md:h-24 …` gets
  `squat:w-[72px] squat:h-[72px]`. Use the arbitrary value: `w-18`/`h-18` are not generated (F12).
- Each arm cell becomes 24px. That is a mouse-and-trackpad layout, and the chevrons (`md:w-5 md:h-5`) still fit.
- As a side effect, this removes D7's horizontal clipping at 768–800px wide on short desktops (except on Filter
  results, whose longer LCD readout still pushes it).
- Desktop at 580px+: unchanged.

### C22: tighter vertical rhythm on short desktops · `Pokedex.tsx`, `TabButton.tsx`, `KeyboardButton.tsx` · verified

Saves about 30px.

- Chassis: `… pt-1.5 sm:pt-2 md:pt-2.5 lg:pt-3 pb-1.5 sm:pb-2 md:pb-2.5 lg:pb-3 …` gets `squat:pt-1.5 squat:pb-1.5`.
- Both desktop panels: `flex flex-col gap-2 sm:gap-2.5 md:gap-2.5 lg:gap-3 …` get `squat:gap-1.5`.
- `TabButtonContainer`: `p-1 sm:p-1.5 md:p-2` gets `squat:p-1`.
- `KeyboardButtonContainer`: `p-1.5 sm:p-2` gets `squat:p-1`. The 44px buttons stay 44px.
- Measured at 768×501: grid 427px, i.e. left `329 + 6 + 92` and right `292 + 6 + 67 + 56`. The whole page is 501px.
- Desktop at 580px+: unchanged.

### C23: Types tabs stack icon over label under 360px · `tailwind.config.js`, `TabButton.tsx` · verified

Builds on C9.

- Add under `theme.extend.screens`: `'narrow': {raw: '(max-width: 359px)'}`. A new raw screen is needed because
  `max-*` variants aren't generated with the raw `md` screen (D10).
- `TabButton` layout (after C9): `flex items-center justify-center gap-1.5 px-1.5 short:gap-1 short:px-1 md:gap-0 md:p-1`
  gets `narrow:flex-col narrow:gap-0.5 narrow:px-0.5`.
- Icon wrapper (after C9): `w-5 h-5 shrink-0 md:w-full md:h-full` gets `narrow:w-4 narrow:h-4`.
- Measured at 320×568 and 280×653: Summary, Matchups and Matrix are whole, each tab is 44px tall, and nothing is truncated.
- Desktop: `narrow` never overlaps `md` (that needs 768px+).

### C24: status LCD fits under 360px · `Pokedex.tsx` (mobile header from C7) · mocked

- Header row (C7's `[refresh][LCD flex-1][newsletter][theme]`): `gap-2` gets `narrow:gap-1`.
- LCD box: `px-2` gets `narrow:px-1`.
- LCD text: `font-mono font-bold text-xs … tracking-wider truncate` gets `narrow:text-[11px] narrow:tracking-normal`.
- Result at 320: readouts of up to 14 characters fit ("#001 BULBASAUR", "#006 CHARIZARD", "TYPE: POISON",
  "TYPE: ELECTRIC"). Longer ones such as "#004 CHARMANDER" still end in an ellipsis. The full name is in the summary
  heading right below, and in the LCD's `aria-label`.
- Decided: 11px, under the spec's 12px floor, but only below 360px wide.
- Mocked on top of the C7 clone. `proposed.css` also models C7's real single-row `gap-2` header. The spec's mock
  kept the old two groups plus 6px margins, which under-reports the LCD's width by about 30px.
- Desktop: unaffected.


### C25: smaller D-pad on narrow desktops · `tailwind.config.js`, `LeftHardwareControls.tsx` (`DPad`) · untested

Fixes D7: below about 840px wide, the D-pad's right arm is clipped by the left panel at every height, iPad
portrait (768×1024) included. This is an intended desktop look change, but only at 768–839px wide.

- Add under `theme.extend.screens`: `'slim': {raw: '(min-width: 768px) and (max-width: 839px)'}`.
- D-pad grid: add `slim:w-[72px] slim:h-[72px]` next to C21's `squat:` pair.
- If 72px still clips on Filter results (its longer LCD readout pushes the D-pad), also give the LCD column
  `min-w-0` with a truncating readout at `slim` and `squat`.
- Verify with `measure.mjs --viewports 768x600,768x800,768x1024,800x800,820x1180`. No part may be clipped
  horizontally (`clippedX`). 840px wide and up must stay byte-identical.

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

  Use every target size, desktop included. Restore the original viewport afterwards, as the existing tests do.
  Cover `PokemonPage`, `TypesPage`, `NewsletterPage` and `EvolutionsPage`. On desktop sizes, also assert that the
  Layout divs don't scroll (`scrollHeight <= clientHeight`).
- Update `components/layout/tests/Layout.test.tsx` for C1.
- Add tests for C8: the navigator arrows call previous and next, and roll over pages.

## Suggested order: three stacked PRs

1. **Fit**: C1–C6, C11, C15, C18–C22, and the no-overflow tests. Every view fits at every size.
2. **Controls**: C7–C10, C13, C14, C16, C23–C25. Header LCD, navigator, tabs, the compact summary, and the narrow
   desktop D-pad.
3. **Light-mode contrast**: C12. Independent of the others; it also fixes desktop.

Every UI PR includes before and after screenshots, uploaded to the `pr-screenshots` branch.

## Not verified yet

- C7 and C8 were mocks: the LCD was a cloned element and the arrows were pseudo-elements. Their size is
  verified, but not their markup or behaviour.
- C10's `short:` label fix, C16 and C17.
- Desktop safety of the real class edits. The phone injection never touched desktop, and the desktop injection
  was diffed at 1024×600 and up. Diff desktop screenshots again after each PR.
- C24 builds on the C7 mock. C25 is untested.
- Real iOS and Android browser bars, and a real on-screen keyboard. The keyboard was simulated as 390×360.
