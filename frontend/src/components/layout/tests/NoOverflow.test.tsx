import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {page} from "@vitest/browser/context";
import {createMemoryRouter, RouterProvider} from "react-router-dom";
import {QueryClientProvider} from "@tanstack/react-query";
import {render} from "vitest-browser-react";
import Layout from "@/components/layout/Layout.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";
import {PokemonPage} from "@/components/pages/PokemonPage.tsx";
import {TypesPage} from "@/components/pages/TypesPage.tsx";
import {NewsletterPage} from "@/components/pages/NewsletterPage.tsx";
import {AccountPage} from "@/components/pages/AccountPage.tsx";
import {EvolutionsPage} from "@/components/pages/EvolutionsPage.tsx";
import {PokemonDetails} from "@/components/pokemon/PokemonDetails.tsx";
import {loader} from "@/loaders/pokemon.ts";
import {http, HttpResponse} from "msw";
import {worker} from "@/test/mocks/worker.ts";
import {MOCK_ACCOUNT} from "@/test/mocks/handlers.ts";
import {signedInHint} from "@/query/signedInHint.ts";
import {Account} from "@/models/account.ts";
import {generateQueryClient} from "@/test/utils/client.tsx";
import {DESKTOP_MEDIA_QUERY} from "@/constants/layout.ts";

// Every target size from docs/ui/small-screen-fit.md: phones in portrait and landscape, then desktops and tablets.
const SIZES: ReadonlyArray<readonly [number, number]> = [
    [320, 568], [360, 640], [375, 667], [390, 844], [430, 932],
    [667, 375], [844, 390],
    [768, 501], [800, 560], [1024, 600], [1280, 720], [1280, 800], [1440, 900], [1920, 1080],
];

// Long enough to wrap, with every section showing.
const LONG_ACCOUNT: Account = {
    ...MOCK_ACCOUNT,
    email: "professor.samuel.oak.of.pallet.town.research.laboratory@pokemon-university.example.com",
    displayName: "ProfessorSamuelOakOfPalletTownResearchLa",
    avatar: {id: 25, name: "pikachu", spriteUrl: "/api/v1/assets/sprites/25.png"},
    favorite: {id: 1, name: "bulbasaur", spriteUrl: "/api/v1/assets/sprites/1.png"},
    pendingEmail: "another.very.long.address.for.the.same.person@pokemon-university.example.com",
};

interface PageCase {
    name: string;
    path: string;
    /** True once the page's data has rendered in whichever layout is showing. */
    ready: (container: HTMLElement) => boolean;
    signedIn?: boolean;
}

const PAGES: PageCase[] = [
    {
        name: "PokemonPage",
        path: "/pokemon/stats",
        ready: (c) => c.querySelector("button[aria-label=\"Play Bulbasaur's cry\"]") !== null
            && c.querySelector("[data-testid='stat-shape']") !== null,
    },
    {
        name: "TypesPage",
        path: "/types",
        ready: (c) => (c.querySelector("[data-testid='right-screen-container']")?.textContent ?? "").includes("Fire"),
    },
    {
        name: "NewsletterPage",
        path: "/newsletter",
        ready: (c) => c.querySelector("input[type=email]") !== null,
    },
    {
        name: "AccountPage",
        path: "/account",
        ready: (c) => c.querySelector("input[type=email]") !== null,
    },
    ...(["profile", "settings", "data"] as const).map((tab): PageCase => ({
        name: `AccountPage ${tab} tab`,
        path: `/account?tab=${tab}`,
        signedIn: true,
        ready: (c) => c.querySelector("button[title='Your data']") !== null,
    })),
    {
        name: "EvolutionsPage",
        path: "/evolutions",
        ready: (c) => (c.textContent ?? "").includes("Coming Soon"),
    },
];

// The app's routes for these pages, inside Layout, as main.tsx builds them.
function renderInLayout(initialPath: string) {
    const queryClient = generateQueryClient();
    const router = createMemoryRouter([
        {
            path: "/",
            element: <Layout/>,
            children: [
                {
                    path: "pokemon",
                    element: <PokemonPage/>,
                    loader: loader(queryClient),
                    children: [{path: "stats", element: <PokemonDetails/>}],
                },
                {path: "types", element: <TypesPage/>},
                {path: "newsletter", element: <NewsletterPage/>},
                {path: "account", element: <AccountPage/>},
                {path: "evolutions", element: <EvolutionsPage/>},
            ],
        },
    ], {initialEntries: [initialPath]});

    return render(
        <DarkModeProvider>
            <QueryClientProvider client={queryClient}>
                <RouterProvider router={router}/>
            </QueryClientProvider>
        </DarkModeProvider>
    );
}

/** The smallest height a Pokédex screen may be squeezed to at any target size. */
const MIN_SCREEN_HEIGHT = 80;

const CONTROLS = "button, a[href], input, select, textarea, [role='tab']";

/** Visible controls in the chassis that aren't inside a scroller (where being out of view is expected). */
function controlsOutsideScrollers(chassis: HTMLElement): HTMLElement[] {
    return Array.from(chassis.querySelectorAll<HTMLElement>(CONTROLS)).filter((control) => {
        const box = control.getBoundingClientRect();
        if (box.width <= 1 || box.height <= 1) return false; // hidden or sr-only
        for (let el = control.parentElement; el && el !== chassis; el = el.parentElement) {
            const {overflowX, overflowY} = getComputedStyle(el);
            if (/auto|scroll/.test(overflowX + overflowY)) return false;
        }
        return true;
    });
}

const nameOf = (el: HTMLElement) =>
    `<${el.tagName.toLowerCase()}> "${el.getAttribute("aria-label") ?? el.textContent?.trim().slice(0, 30) ?? ""}"`;

const nextFrame = () => new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));

describe("No page overflow at any target size", () => {
    let originalWidth = 1280;
    let originalHeight = 800;

    beforeEach(() => {
        originalWidth = window.innerWidth;
        originalHeight = window.innerHeight;
    });

    afterEach(async () => {
        await page.viewport(originalWidth, originalHeight);
        signedInHint.set(false);
    });

    it.each(PAGES)("$name fits in one viewport, and only the Pokédex screens scroll", async ({name, path, ready, signedIn}) => {
        if (signedIn) worker.use(http.get("/api/v1/account", () => HttpResponse.json(LONG_ACCOUNT)));
        await page.viewport(SIZES[0][0], SIZES[0][1]);
        const {container} = renderInLayout(path);
        const failures: string[] = [];

        for (const [width, height] of SIZES) {
            await page.viewport(width, height);
            const desktop = window.matchMedia(DESKTOP_MEDIA_QUERY).matches;

            // The Pokédex swaps layouts (and remounts its screens) at md, so wait for the right one and its data
            await vi.waitFor(() => {
                expect(window.innerWidth).toBe(width);
                expect(window.innerHeight).toBe(height);
                const layout = desktop ? ".hidden.md\\:grid" : "[data-testid='pokedex-mobile-clamshell']";
                expect(container.querySelector(layout)).not.toBeNull();
                expect(ready(container)).toBe(true);
            });
            await Promise.all(Array.from(container.querySelectorAll("img"))
                .map((img) => img.decode().catch(() => undefined)));
            await nextFrame();
            await nextFrame();

            const size = `${width}x${height}`;
            const root = document.scrollingElement!;
            if (root.scrollHeight > window.innerHeight) {
                failures.push(`${size}: page scrollHeight ${root.scrollHeight} > innerHeight ${window.innerHeight}`);
            }
            if (root.scrollWidth > window.innerWidth) {
                failures.push(`${size}: page scrollWidth ${root.scrollWidth} > innerWidth ${window.innerWidth}`);
            }

            // Layout clips at one viewport, so also check that the Pokédex isn't cut off instead of scrolling
            const chassisEl = container.querySelector<HTMLElement>("[data-testid='pokedex-chassis']")!;
            const chassis = chassisEl.getBoundingClientRect();
            if (chassis.bottom > window.innerHeight || chassis.right > window.innerWidth) {
                failures.push(`${size}: chassis ends at ${chassis.right}x${chassis.bottom}, outside the viewport`);
            }

            // The chassis clips (overflow-hidden), so a control pushed past its edge would vanish without
            // overflowing the page. Every visible control outside a scroller must sit inside the chassis's box.
            for (const control of controlsOutsideScrollers(chassisEl)) {
                const box = control.getBoundingClientRect();
                if (box.top < chassis.top - 1 || box.bottom > chassis.bottom + 1
                    || box.left < chassis.left - 1 || box.right > chassis.right + 1) {
                    failures.push(`${size}: ${nameOf(control)} at ${Math.round(box.left)},${Math.round(box.top)}–`
                        + `${Math.round(box.right)},${Math.round(box.bottom)} is clipped by the chassis`);
                }
            }

            // Each Pokédex screen keeps a usable height instead of being squeezed to nothing
            for (const region of container.querySelectorAll<HTMLElement>("[role='region']")) {
                if (region.getBoundingClientRect().height < MIN_SCREEN_HEIGHT) {
                    failures.push(`${size}: screen "${region.getAttribute("aria-label")}" is only `
                        + `${Math.round(region.getBoundingClientRect().height)}px tall`);
                }
            }

            if (desktop) {
                // Layout's outer and inner divs must not become scrollers of their own
                const inner = container.querySelector("main")!.parentElement!;
                const outer = inner.parentElement!;
                for (const [name, div] of [["outer", outer], ["inner", inner]] as const) {
                    if (div.scrollHeight > div.clientHeight) {
                        failures.push(`${size}: Layout ${name} div scrollHeight ${div.scrollHeight} > clientHeight ${div.clientHeight}`);
                    }
                }
            }
        }

        expect(failures, `${name} overflows`).toEqual([]);
    });
});
