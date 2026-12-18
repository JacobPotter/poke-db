// No-page-scroll acceptance check for the PokeDB Pokédex, at every size (phones and the `md` desktop layout).
// Covers desktop sizes, desktop parts, clipping by any overflow ancestor,
// and nested page scrollers (Layout's own overflow-y-auto divs), not only document.scrollingElement.
//
// Run from frontend/ with the dev server on :5173 (so `playwright` resolves from its node_modules).
// Results go to $TMPDIR/pokedb-small-screen unless --out / --json say otherwise:
//   node <path>/measure.mjs                       # current state: screenshots + measurements.json, exit 1 on overflow
//   node <path>/measure.mjs --check               # no screenshots, just the pass/fail table
//   node <path>/measure.mjs --inject my-change.css --out <dir>/proposed --tag proposed
//   node <path>/measure.mjs --views stats1,evo133 --viewports 360x640,667x375 --themes light
//   node <path>/measure.mjs --webkit              # adds the iOS sanity runs (375x667, 390x844 stats in WebKit)
//
// Fails (exit 1) when, at any target viewport, the page scrolls vertically or horizontally, any element outside
// the two screens scrolls vertically (e.g. Layout's md:overflow-y-auto div), or a Pokédex part ends outside the
// viewport or outside an ancestor that clips it (overflow hidden/auto). Screens may scroll inside.
//   --viewports 1024x600,320x568   any WxH list; sizes not in ALL_VIEWPORTS are accepted too.
//   --desktop-only / --phone-only  restrict to the md layout's sizes or to the clamshell's sizes.
import {createRequire} from 'node:module';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const require = createRequire(path.join(process.env.PW_FRONTEND ?? process.cwd(), 'package.json'));
const {chromium, webkit} = require('playwright');

// Results go to a temp folder by default, never into the repo.
const RESULTS = process.env.POKEDB_RESULTS ?? path.join(os.tmpdir(), 'pokedb-small-screen');
const args = process.argv.slice(2);
const flag = (name) => args.includes(`--${name}`);
const opt = (name, def) => {
    const i = args.indexOf(`--${name}`);
    return i >= 0 ? args[i + 1] : def;
};

const BASE = opt('base', 'http://localhost:5173');
const OUT = path.resolve(opt('out', path.join(RESULTS, 'now')));
const TAG = opt('tag', 'now');
const JSON_OUT = path.resolve(opt('json', path.join(RESULTS, TAG === 'now' ? 'measurements.json' : `measurements-${TAG}.json`)));
const INJECT = opt('inject', null);
const INJECT_JS = opt('inject-js', null);
const SHOTS = !flag('check');
const CONCURRENCY = Number(opt('concurrency', 4));

// Phones (clamshell) first, then the md desktop layout: (min-width: 768px) and (min-height: 501px).
const ALL_VIEWPORTS = [
    {w: 320, h: 568}, {w: 360, h: 640}, {w: 375, h: 667}, {w: 390, h: 844}, {w: 430, h: 932},
    {w: 667, h: 375}, {w: 844, h: 390},
    {w: 768, h: 501}, {w: 800, h: 560}, {w: 1024, h: 600}, {w: 1280, h: 720}, {w: 1280, h: 800},
    {w: 1440, h: 900}, {w: 1920, h: 1080},
];
const isDesktopSize = (v) => v.w >= 768 && v.h >= 501;
const vpFilter = opt('viewports', null)?.split(',');
let VIEWPORTS = vpFilter
    ? vpFilter.map(s => ALL_VIEWPORTS.find(v => `${v.w}x${v.h}` === s) ?? {w: Number(s.split('x')[0]), h: Number(s.split('x')[1])})
    : ALL_VIEWPORTS;
if (flag('desktop-only')) VIEWPORTS = VIEWPORTS.filter(isDesktopSize);
if (flag('phone-only')) VIEWPORTS = VIEWPORTS.filter(v => !isDesktopSize(v));
const THEMES = opt('themes', 'light,dark').split(',');

async function settle(page) {
    await page.waitForSelector('[data-testid=pokedex-chassis]', {timeout: 15000});
    await page.waitForLoadState('networkidle').catch(() => undefined);
    await page.waitForFunction(() => [...document.images].every(i => i.complete), null, {timeout: 8000}).catch(() => undefined);
    await page.waitForTimeout(350);
}

const VIEWS = {
    stats1: {name: 'pokemon-stats1', url: '/pokemon/stats?pokemonId=1'},
    // ?pokemonId= is ignored on load (the page's first Pokémon is shown), so pick from the thumbnail strip.
    stats6: {name: 'pokemon-stats6', url: '/pokemon/stats?page=1', after: (page) => page.getByRole('button', {name: 'Charizard #006'}).click()},
    // Pages hold 8 Pokémon on phones and 6 on desktop, so Eevee is on page 17 or 23.
    evo133: {name: 'pokemon-evolution133', url: (vp) => `/pokemon/evolutions?page=${isDesktopSize(vp) ? 23 : 17}`, after: (page) => page.getByRole('button', {name: 'Eevee #133'}).click()},
    evo1: {name: 'pokemon-evolution1', url: '/pokemon/evolutions?pokemonId=1'},
    filter: {
        name: 'pokemon-filter', url: '/pokemon/stats?pokemonId=1', after: async (page) => {
            await page.getByRole('radio', {name: 'Filter'}).click();
            await page.waitForSelector('#pokemonName');
        }
    },
    results: {
        name: 'pokemon-results', url: '/pokemon/stats?pokemonId=1', after: async (page) => {
            await page.getByRole('radio', {name: 'Filter'}).click();
            await page.waitForSelector('#pokemonType');
            await page.selectOption('#pokemonType', 'fire');
            await page.getByRole('button', {name: 'Apply Filter'}).click();
            await page.waitForSelector('section[aria-label="Filter results"]', {timeout: 10000});
        }
    },
    types: {name: 'types-main', url: '/types'},
    evolutions: {name: 'evolutions-main', url: '/evolutions'},
    moves: {name: 'moves-main', url: '/moves'},
    newsletter: {name: 'newsletter-main', url: '/newsletter'},
};
const viewFilter = opt('views', null)?.split(',');
const VIEW_KEYS = viewFilter ?? Object.keys(VIEWS);

// Runs in the page: everything we record for one state.
function collect() {
    const round = (n) => Math.round(n * 10) / 10;
    const box = (el) => {
        if (!el) return null;
        const b = el.getBoundingClientRect();
        return {top: round(b.top), bottom: round(b.bottom), h: round(b.height), w: round(b.width)};
    };
    const q = (s) => document.querySelector(s);
    const chassis = q('[data-testid=pokedex-chassis]');
    const pokedexRoot = chassis?.parentElement;
    const antenna = pokedexRoot && pokedexRoot.firstElementChild !== chassis ? pokedexRoot.firstElementChild : null;
    const header = chassis?.querySelector('[role=switch]')?.closest('[data-testid=pokedex-chassis] > div') ?? null;
    const last = chassis?.lastElementChild;
    const chin = last && last.getAttribute('aria-hidden') === 'true' && !last.dataset.testid ? last : null;
    const leftContainer = q('[data-testid=left-screen-container]');
    const leftHousing = leftContainer?.firstElementChild;
    const leftViewport = leftHousing ? [...leftHousing.children].find(c => getComputedStyle(c).overflowY === 'auto') : null;
    const statusDots = leftHousing?.lastElementChild?.getAttribute('aria-hidden') === 'true' ? leftHousing.lastElementChild : null;
    const right = q('[data-testid=right-screen-container]');
    const desktopGrid = q('[data-testid=desktop-hinge]')?.nextElementSibling ?? null;
    const isDesktop = Boolean(desktopGrid);

    const parts = {
        layoutRoot: box(q('#root > div')),
        pokedexRoot: box(pokedexRoot),
        antenna: box(antenna),
        header: box(header),
        chassis: box(chassis),
        clamshell: box(q('[data-testid=pokedex-mobile-clamshell]')),
        clamshellUpper: box(q('[data-testid=clamshell-upper]')),
        clamshellLower: box(q('[data-testid=clamshell-lower]')),
        leftScreen: box(leftContainer),
        leftViewport: box(leftViewport),
        leftStatusDots: box(statusDots),
        thumbSlider: box(q('[data-testid=tab-button-keypad-grid]')),
        hinge: box(q('[data-testid=mobile-hinge]')),
        rightScreen: box(right),
        viewPills: box(q('[data-testid=keyboard-button-container]')),
        controls: box(q('[data-testid=left-hardware-controls]')),
        dpad: box(q('[data-testid=left-hardware-controls] [role=group]')),
        chin: isDesktop ? null : box(chin),
        // Desktop (md) parts.
        desktopHinge: box(q('[data-testid=desktop-hinge]')),
        desktopGrid: box(desktopGrid),
        leftPanel: box(desktopGrid?.children[0]),
        rightPanel: box(desktopGrid?.children[2]),
        divider: isDesktop ? box(chin) : null,
    };

    const scrollInfo = (el) => el ? {
        overflowY: getComputedStyle(el).overflowY,
        scrollH: el.scrollHeight, clientH: el.clientHeight,
        overflows: el.scrollHeight > el.clientHeight + 1,
    } : null;

    // Interactive elements inside the Pokédex smaller than 44x44 (and 24x24, the WCAG 2.2 AA floor).
    const interactive = [...(pokedexRoot?.querySelectorAll('button, a[href], input, select, textarea, [role=button], [role=radio], [role=switch], [tabindex="0"]') ?? [])]
        .filter(el => el.checkVisibility?.() ?? true);
    const small = [];
    const seen = new Set();
    for (const el of interactive) {
        const b = el.getBoundingClientRect();
        if (b.width === 0 || b.height === 0) continue;
        if (b.width >= 44 && b.height >= 44) continue;
        const label = (el.getAttribute('aria-label') || el.textContent || el.tagName).trim().replace(/\s+/g, ' ').slice(0, 40);
        const key = `${label}|${Math.round(b.width)}x${Math.round(b.height)}`;
        if (seen.has(key)) continue;
        seen.add(key);
        small.push({label, w: round(b.width), h: round(b.height), under24: b.width < 24 || b.height < 24});
    }

    // Text rendered under 12px, and an approximate contrast check (solid backgrounds only).
    const parse = (c) => {
        const m = c.match(/rgba?\(([^)]+)\)/);
        if (!m) return null;
        const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number);
        return {r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1};
    };
    const lum = ({r, g, b}) => {
        const f = (v) => {
            v /= 255;
            return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
        };
        return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
    };
    const over = (top, bottom) => ({
        r: top.r * top.a + bottom.r * (1 - top.a),
        g: top.g * top.a + bottom.g * (1 - top.a),
        b: top.b * top.a + bottom.b * (1 - top.a), a: 1,
    });
    const background = (el) => {
        const layers = [];
        for (let n = el; n; n = n.parentElement) {
            const cs = getComputedStyle(n);
            if (cs.backgroundImage && cs.backgroundImage !== 'none') return null; // gradient: unknown
            const c = parse(cs.backgroundColor);
            if (c && c.a > 0) {
                layers.push(c);
                if (c.a >= 1) break;
            }
        }
        let bg = {r: 255, g: 255, b: 255, a: 1};
        for (const l of layers.reverse()) bg = over(l, bg);
        return bg;
    };
    const smallText = [];
    const lowContrast = [];
    const seenText = new Set();
    const walker = document.createTreeWalker(pokedexRoot ?? document.body, NodeFilter.SHOW_TEXT);
    for (let t = walker.nextNode(); t; t = walker.nextNode()) {
        const text = t.textContent.trim();
        if (!text) continue;
        const el = t.parentElement;
        if (!el || !(el.checkVisibility?.() ?? true)) continue;
        if (el.closest('title')) continue;
        const cs = getComputedStyle(el);
        let size = parseFloat(cs.fontSize);
        const svg = el.closest('svg');
        if (svg) size *= svg.getScreenCTM()?.a ?? 1;
        const b = el.getBoundingClientRect();
        if (b.width === 0 || b.height === 0) continue;
        const key = `${text.slice(0, 30)}|${Math.round(size * 10)}`;
        if (size < 12 && !seenText.has(key)) {
            seenText.add(key);
            smallText.push({text: text.slice(0, 40), px: round(size)});
        }
        if (!svg) {
            const fg = parse(cs.color);
            const bg = background(el);
            if (fg && bg) {
                const f = over(fg, bg);
                const L1 = lum(f), L2 = lum(bg);
                const ratio = (Math.max(L1, L2) + 0.05) / (Math.min(L1, L2) + 0.05);
                const large = size >= 24 || (size >= 18.66 && Number(cs.fontWeight) >= 700);
                const ck = `${text.slice(0, 30)}`;
                if (ratio < (large ? 3 : 4.5) && !seenText.has('c' + ck)) {
                    seenText.add('c' + ck);
                    lowContrast.push({text: text.slice(0, 40), ratio: round(ratio), px: round(size)});
                }
            }
        }
    }

    const se = document.scrollingElement;
    const keys = ['antenna', 'header', 'leftScreen', 'thumbSlider', 'hinge', 'rightScreen', 'viewPills', 'controls', 'chin',
        'desktopGrid', 'leftPanel', 'rightPanel', 'divider'];
    const els = {
        antenna, header, leftScreen: leftContainer, thumbSlider: q('[data-testid=tab-button-keypad-grid]'),
        hinge: q('[data-testid=mobile-hinge]'), rightScreen: right, viewPills: q('[data-testid=keyboard-button-container]'),
        controls: q('[data-testid=left-hardware-controls]'), chin: isDesktop ? null : chin,
        desktopGrid, leftPanel: desktopGrid?.children[0], rightPanel: desktopGrid?.children[2], divider: isDesktop ? chin : null,
    };
    // A part is clipped when it ends outside the viewport, or outside any ancestor whose overflow clips it.
    const clipReason = (el) => {
        if (!el) return null;
        const b = el.getBoundingClientRect();
        if (b.height === 0) return null;
        if (b.bottom > innerHeight + 0.5 || b.top < -0.5) return 'viewport';
        for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
            const cs = getComputedStyle(a);
            if (cs.overflowY === 'visible' || cs.display === 'contents') continue;
            const ab = a.getBoundingClientRect();
            if (b.bottom > ab.bottom + 0.5 || b.top < ab.top - 0.5) return a.dataset.testid ?? a.tagName.toLowerCase();
        }
        return null;
    };
    const clipped = keys.filter(k => clipReason(els[k]));
    // Information only (not a failure): parts cut off sideways by a clipping ancestor, e.g. the D-pad at 768px wide.
    const clipXReason = (el) => {
        if (!el) return null;
        const b = el.getBoundingClientRect();
        if (b.width === 0) return null;
        for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
            const cs = getComputedStyle(a);
            if (cs.overflowX === 'visible' || cs.display === 'contents') continue;
            const ab = a.getBoundingClientRect();
            if (b.right > ab.right + 0.5 || b.left < ab.left - 0.5) return a.dataset.testid ?? a.tagName.toLowerCase();
        }
        return null;
    };
    const xEls = {...els, dpad: q('[data-testid=left-hardware-controls] [role=group]'), header};
    const clippedX = Object.keys(xEls).filter(k => clipXReason(xEls[k]));
    // Information only: visible labels cut with an ellipsis (status LCD, tab labels).
    const truncated = [...(pokedexRoot?.querySelectorAll('*') ?? [])]
        .filter(el => getComputedStyle(el).textOverflow === 'ellipsis' && el.scrollWidth > el.clientWidth + 1 && (el.checkVisibility?.() ?? true) && el.textContent.trim())
        .map(el => el.textContent.trim().slice(0, 30));
    const clippedBy = Object.fromEntries(clipped.map(k => [k, clipReason(els[k])]));
    // Elements outside the two screens that scroll vertically: they are page scroll, whatever the document does.
    const screenRoots = [leftViewport, right].filter(Boolean);
    const pageScrollers = [];
    const innerScrollers = [];
    for (const el of document.querySelectorAll('body *')) {
        const cs = getComputedStyle(el);
        if (!['auto', 'scroll'].includes(cs.overflowY)) continue;
        if (el.scrollHeight <= el.clientHeight + 1) continue;
        const label = el.dataset.testid ?? (el.id ? '#' + el.id : el.tagName.toLowerCase() + '.' + [...el.classList].slice(0, 3).join('.'));
        const entry = {label, scrollH: el.scrollHeight, clientH: el.clientHeight, excess: el.scrollHeight - el.clientHeight};
        if (screenRoots.some(r => r === el || r.contains(el))) innerScrollers.push(entry); else pageScrollers.push(entry);
    }
    return {
        innerWidth, innerHeight,
        scrollHeight: se.scrollHeight, scrollWidth: se.scrollWidth,
        overflow: se.scrollHeight - innerHeight,
        overflowX: se.scrollWidth - innerWidth,
        chassisClipped: chassis ? chassis.scrollHeight > chassis.clientHeight + 1 : null,
        clipped, clippedBy, pageScrollers, innerScrollers, clippedX, truncated,
        screenSizes: {left: leftViewport ? Math.round(leftViewport.clientHeight) : null, right: right ? Math.round(right.clientHeight) : null},
        mobileLayout: Boolean(q('[data-testid=pokedex-mobile-clamshell]')),
        parts,
        screens: {left: scrollInfo(leftViewport), right: scrollInfo(right)},
        smallTargets: small,
        smallText,
        lowContrast,
    };
}

async function run(browserType, browserName, vp, theme, viewKey, extra = {}) {
    const view = VIEWS[viewKey];
    const portrait = vp.h > vp.w;
    const browser = await browserType.launch();
    const context = await browser.newContext({
        viewport: {width: vp.w, height: vp.h},
        deviceScaleFactor: 2,
        // Phones get a touch, mobile context; md sizes a desktop one (mouse, hover). WebKit has no isMobile.
        ...(isDesktopSize(vp) ? {} : (browserName === 'chromium' ? {isMobile: true, hasTouch: true} : {hasTouch: true})),
        colorScheme: theme,
    });
    await context.addInitScript(([t, css]) => {
        localStorage.setItem('theme', t);
        const add = () => {
            const s = document.createElement('style');
            // Hide the dev-only React Query devtools toggle so it doesn't sit in the screenshots.
            s.textContent = `.tsqd-parent-container{display:none!important}\n${css ?? ''}`;
            document.head.appendChild(s);
        };
        if (document.head) add(); else document.addEventListener('DOMContentLoaded', add);
    }, [theme, INJECT ? fs.readFileSync(INJECT, 'utf8') : null]);
    const page = await context.newPage();
    const id = `${view.name}-${vp.w}x${vp.h}-${theme}${extra.suffix ?? ''}${browserName === 'webkit' ? '-webkit' : ''}`;
    try {
        await page.goto(BASE + (typeof view.url === 'function' ? view.url(vp) : view.url));
        await settle(page);
        if (view.after) {
            await view.after(page);
            await settle(page);
        }
        if (INJECT_JS) {
            await page.evaluate(fs.readFileSync(INJECT_JS, 'utf8'));
            await page.waitForTimeout(100);
        }
        if (extra.focus) {
            await page.locator(extra.focus).first().focus();
            await page.waitForTimeout(200);
        }
        // Measure and shoot from the top, as a visitor lands (clicks may have scrolled the page).
        await page.evaluate(() => window.scrollTo(0, 0));
        await page.waitForTimeout(100);
        const m = await page.evaluate(collect);
        if (SHOTS) {
            fs.mkdirSync(OUT, {recursive: true});
            await page.screenshot({path: path.join(OUT, `${id}-viewport.png`), animations: 'disabled'});
            await page.screenshot({path: path.join(OUT, `${id}-full.png`), fullPage: true, animations: 'disabled'});
        }
        return {id, browser: browserName, view: view.name, viewport: `${vp.w}x${vp.h}`, orientation: portrait ? 'portrait' : 'landscape', theme, ...extra, ...m};
    } catch (e) {
        return {id, browser: browserName, view: view.name, viewport: `${vp.w}x${vp.h}`, theme, error: String(e).slice(0, 300)};
    } finally {
        await browser.close();
    }
}

const jobs = [];
for (const vp of VIEWPORTS) for (const theme of THEMES) for (const k of VIEW_KEYS) {
    jobs.push(() => run(chromium, 'chromium', vp, theme, k));
}
if (!flag('no-extra') && !viewFilter) {
    // On-screen keyboard stand-in: the newsletter form at 390 wide with ~360px of height, input focused.
    for (const theme of THEMES) {
        jobs.push(() => run(chromium, 'chromium', {w: 390, h: 360}, theme, 'newsletter', {suffix: '-keyboard', focus: 'input[type=email]', acceptance: false}));
    }
}
if (flag('webkit')) {
    // iOS sanity runs, plus Safari-on-Mac sanity at the short desktop sizes.
    for (const vp of [{w: 320, h: 568}, {w: 375, h: 667}, {w: 390, h: 844}]) {
        jobs.push(() => run(webkit, 'webkit', vp, 'light', 'stats1'));
    }
    for (const vp of [{w: 768, h: 501}, {w: 1024, h: 600}, {w: 1280, h: 800}]) {
        for (const k of ['stats1', 'types', 'newsletter']) jobs.push(() => run(webkit, 'webkit', vp, 'light', k));
    }
}

const results = [];
let next = 0;
await Promise.all(Array.from({length: CONCURRENCY}, async () => {
    while (next < jobs.length) {
        const j = jobs[next++];
        const r = await j();
        results.push(r);
        const status = r.error ? `ERROR ${r.error}` : `overflow=${r.overflow} x=${r.overflowX}${r.pageScrollers?.length ? ` scrollers=${r.pageScrollers.map(p => `${p.label}+${p.excess}`).join(',')}` : ''}${r.clipped?.length ? ` clipped=${r.clipped.map(k => `${k}<${r.clippedBy[k]}`).join(',')}` : ''} screens=${r.screenSizes?.left}/${r.screenSizes?.right}${r.clippedX?.length ? ` [info: x-clipped ${r.clippedX}]` : ''}${r.truncated?.length ? ` [info: truncated ${JSON.stringify(r.truncated)}]` : ''}`;
        console.log(`${r.id.padEnd(48)} ${status}`);
    }
}));
results.sort((a, b) => a.id.localeCompare(b.id));
fs.mkdirSync(path.dirname(JSON_OUT), {recursive: true});
fs.writeFileSync(JSON_OUT, JSON.stringify(results, null, 2));

const failures = results.filter(r => r.acceptance !== false && (r.error || r.overflow > 0 || r.overflowX > 0 || (r.clipped?.length ?? 0) > 0 || (r.pageScrollers?.length ?? 0) > 0));
console.log(`\n${results.length} runs, ${failures.length} failing. Measurements: ${JSON_OUT}`);
for (const f of failures) {
    console.log(`FAIL ${f.id}: ${f.error ?? `page overflow ${f.overflow}px, horizontal ${f.overflowX}px${f.pageScrollers?.length ? `, page scrollers: ${f.pageScrollers.map(p => `${p.label} +${p.excess}`).join(', ')}` : ''}${f.clipped?.length ? `, clipped: ${f.clipped.map(k => `${k} by ${f.clippedBy[k]}`).join(', ')}` : ''}`}`);
}
process.exit(failures.length ? 1 : 0);
