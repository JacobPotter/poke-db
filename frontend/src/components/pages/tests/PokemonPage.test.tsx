import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {ReactElement} from "react";
import {page, userEvent} from "@vitest/browser/context";
import {PokemonPage} from "@/components/pages/PokemonPage.tsx";
import {loader} from "@/loaders/pokemon.ts";
import {render} from "@/test/utils";
import {createMemoryRouter, RouterProvider} from "react-router-dom";
import {QueryClientProvider} from "@tanstack/react-query";
import {generateQueryClient} from "@/test/utils/client.tsx";
import {render as VBRRender} from "vitest-browser-react";
import Layout from "@/components/layout/Layout.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";
import {PokemonDetails} from "@/components/pokemon/PokemonDetails.tsx";
import {EvolutionChainSummary} from "@/components/pokemon/EvolutionChainSummary.tsx";
import {loader as evolutionChainLoader} from "@/loaders/evolutionChain.ts";
import {worker} from "@/test/mocks/worker.ts";
import {http} from "msw";

// On a phone the Pokédex fills the height Layout gives it, so mobile renders need a viewport-tall parent.
const fullHeight = (ui: ReactElement) => <div className="h-dvh">{ui}</div>;

// The active Pokémon, read from the sprite's cry button in the phone layout.
const activeCry = (container: HTMLElement, name: string) =>
    container.querySelector(`[data-testid='pokedex-mobile-clamshell'] button[aria-label="Play ${name}'s cry"]`);

describe('PokemonPage', () => {
    let originalWidth = 1280;
    let originalHeight = 800;

    beforeEach(async () => {
        originalWidth = window.innerWidth;
        originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
    });

    afterEach(async () => {
        await page.viewport(originalWidth, originalHeight);
    });

    it("should render properly with active pokemon on desktop", async () => {
        const {container} = render(<PokemonPage/>, {}, loader);

        // Wait until loaded data renders in container
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
            expect(container.textContent).toContain("Bulbasaur");
            expect(container.textContent).toContain("Base Stats");
        });

        const cards = container.querySelectorAll(".hidden.md\\:grid button[aria-label*='#']");
        expect(cards.length).toBe(6);

        // Both screens are named scroll regions
        expect(container.querySelector("[role='region'][aria-label='Pokémon summary']")).not.toBeNull();
        expect(container.querySelector("[role='region'][aria-label='Pokémon details']")).not.toBeNull();
    });

    it("should clamp invalid pageSize query parameters to default 6 items per page on desktop", async () => {
        const {container} = render(
            <PokemonPage/>,
            {},
            loader,
            {pageSize: "invalid_param_999"}
        );

        // 12 total pokemon with clamped 6 items/page equals 6 cards on desktop
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const cards = container.querySelectorAll(".hidden.md\\:grid button[aria-label*='#']");
        expect(cards.length).toBe(6);
    });

    it("should paginate with 8 items per page on mobile viewports, rolling over to the next page past the last thumbnail", async () => {
        await page.viewport(390, 844);
        const {getByRole, container} = render(
            fullHeight(<PokemonPage/>),
            {},
            loader
        );

        // Wait for initial pokemon to load on mobile
        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        const strip = container.querySelector("[data-testid='pokedex-mobile-clamshell'] [data-testid='pokemon-list']")!;
        expect(strip.querySelectorAll("button").length).toBe(8);

        // Select the page's last Pokémon, then swipe on to the next one: it is the first of page 2
        await getByRole("button", {name: "Wartortle #008"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle")).not.toBeNull();
        });

        const screen = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='left-screen-container']")!;
        const init = {bubbles: true, isPrimary: true, pointerType: "touch", clientY: 200};
        screen.dispatchEvent(new PointerEvent("pointerdown", {...init, clientX: 300}));
        screen.dispatchEvent(new PointerEvent("pointerup", {...init, clientX: 100}));

        await vi.waitFor(() => {
            expect(activeCry(container, "Blastoise")).not.toBeNull();
        });
    });

    it("should show sprite selector buttons on mobile viewports, leave the hardware controls out, and select by thumbnail", async () => {
        await page.viewport(390, 844);
        const {getByRole, container} = render(
            fullHeight(<PokemonPage/>),
            {},
            loader
        );

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        // The thumbnail strip is shown on mobile too, as a sideways-scrolling row
        const mobileStrip = container.querySelector("[data-testid='pokedex-mobile-clamshell'] [data-testid='pokemon-list']");
        expect(mobileStrip).not.toBeNull();
        expect(mobileStrip?.className).toContain("overflow-x-auto");

        // The D-pad, Play Cry button and status readout stay on desktop: swipe, the thumbnails and the
        // sprite's own cry button cover them on a phone
        const mobileContainer = container.querySelector("[data-testid='pokedex-mobile-clamshell']");
        expect(mobileContainer).not.toBeNull();
        expect(container.querySelector("[data-testid='left-hardware-controls']")).toBeNull();
        expect(container.querySelector("button[aria-label^='D-Pad']")).toBeNull();

        // Thumbnails pick a Pokémon (Bulbasaur -> Ivysaur -> Bulbasaur)
        await getByRole("button", {name: "Ivysaur #002"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Ivysaur")).not.toBeNull();
        });

        await getByRole("button", {name: "Bulbasaur #001"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });
    });

    it("should navigate to next page and update active pokemon when clicking D-Pad down on desktop", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const dpadDown = getByRole("button", {name: "D-Pad Down"});
        expect(dpadDown).toBeTruthy();

        await dpadDown.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#007 SQUIRTLE");
        });
    });

    it("should select pokemon and highlight active button when clicking a sprite button in TabButtons", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const ivysaurBtn = getByRole("button", {name: "Ivysaur #002"});
        expect(ivysaurBtn).toBeTruthy();

        await ivysaurBtn.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#002 IVYSAUR");
            expect(ivysaurBtn.element().className).toContain("ring-amber-400");
        });
    });

    it("should render 3 tactile hardware pill radio buttons with backlit LED glow, radiogroup semantics, and top header refresh button", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const radiogroup = getByRole("radiogroup", {name: "Right screen view selection"});
        expect(radiogroup).toBeTruthy();

        const statsBtn = getByRole("radio", {name: "View Base Stats"});
        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
        const filterBtn = getByRole("radio", {name: "Filter"});
        const refreshBtn = getByRole("button", {name: "Refresh Pokemon Data"});

        expect(statsBtn).toBeTruthy();
        expect(evolutionsBtn).toBeTruthy();
        expect(filterBtn).toBeTruthy();
        expect(refreshBtn).toBeTruthy();

        // Check active stats tab has aria-checked="true", glowing red LED shadow, and NO yellow outline ring
        expect(statsBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(statsBtn.element().getAttribute("tabindex")).toBe("0");
        expect(statsBtn.element().className).toContain("shadow-[0_0_16px_rgba(239,68,68,0.85)");
        expect(statsBtn.element().className).not.toContain("ring-amber-400");

        // Other radios are not selected
        expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("false");
        expect(evolutionsBtn.element().getAttribute("tabindex")).toBe("-1");
        expect(filterBtn.element().getAttribute("aria-checked")).toBe("false");
        expect(filterBtn.element().getAttribute("tabindex")).toBe("-1");

        // DualPillVents flank the pill buttons; only the active layout is rendered
        const desktopVents = container.querySelectorAll(".hidden.md\\:grid [data-testid='dual-pill-vents']");
        expect(desktopVents.length).toBe(2);
        const allVents = container.querySelectorAll("[data-testid='dual-pill-vents']");
        expect(allVents.length).toBe(2);

        await evolutionsBtn.click();
        await vi.waitFor(() => {
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(statsBtn.element().getAttribute("aria-checked")).toBe("false");
            expect(evolutionsBtn.element().className).toContain("shadow-[0_0_16px_rgba(56,189,248,0.85)");
            expect(evolutionsBtn.element().className).not.toContain("ring-amber-400");
        });

        await refreshBtn.click();
    });

    it("should toggle filter form and manage mutually exclusive radio selection", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const filterBtn = getByRole("radio", {name: "Filter"});
        const statsBtn = getByRole("radio", {name: "View Base Stats"});
        expect(filterBtn).toBeTruthy();

        await filterBtn.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Filter Pokemon");
        });

        const activeFilterBtn = getByRole("radio", {name: "Filter"});
        expect(activeFilterBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(statsBtn.element().getAttribute("aria-checked")).toBe("false");
        expect(activeFilterBtn.element().className).toContain("shadow-[0_0_16px_rgba(245,158,11,0.85)");
        expect(activeFilterBtn.element().className).not.toContain("ring-amber-400");

        // Activating the already checked Filter radio must not toggle it off
        await activeFilterBtn.click();
        expect(activeFilterBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(container.textContent).toContain("Filter Pokemon");

        // Selecting another radio closes the filter and selects that view
        await statsBtn.click();

        await vi.waitFor(() => {
            expect(statsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(activeFilterBtn.element().getAttribute("aria-checked")).toBe("false");
        });
    });

    it("should list filter matches with a count and a clearable chip", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        await getByRole("radio", {name: "Filter"}).click();
        await getByRole("textbox", {name: "Pokemon Name"}).fill("char");
        await getByRole("button", {name: "Apply Filter"}).click();

        // The right screen lists every match instead of jumping straight to the first one
        const results = () => container.querySelector<HTMLElement>(".hidden.md\\:grid section[aria-label='Filter results']");
        await vi.waitFor(() => {
            expect(results()?.textContent).toContain("3 matches");
        });
        expect(results()?.textContent).toContain("Charmander");
        expect(results()?.textContent).toContain("Charizard");
        expect(container.querySelector("[data-testid='filter-chip']")?.textContent).toContain("Filtered: “char”");
        expect(getByRole("radio", {name: "Filter"}).element().getAttribute("aria-checked")).toBe("true");

        // Picking a match shows its stats
        const charmeleon = Array.from(results()!.querySelectorAll("button")).find(b => b.textContent?.includes("Charmeleon"));
        await userEvent.click(charmeleon!);
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#005 CHARMELEON");
            expect(container.textContent).toContain("Base Stats");
        });
        expect(getByRole("radio", {name: "View Base Stats"}).element().getAttribute("aria-checked")).toBe("true");

        // The chip stays until the filter is cleared; the selection survives when it is still listed
        await getByRole("button", {name: "Clear filter"}).click();
        await vi.waitFor(() => {
            expect(container.querySelector("[data-testid='filter-chip']")).toBeNull();
            expect(container.querySelector(".hidden.md\\:grid button[aria-label='Bulbasaur #001']")).not.toBeNull();
            expect(container.textContent).toContain("#005 CHARMELEON");
        });
    });

    it("should say when nothing matches the filter", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        await getByRole("radio", {name: "Filter"}).click();
        await getByRole("textbox", {name: "Pokemon Name"}).fill("mewtwo");
        await getByRole("button", {name: "Apply Filter"}).click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("No Pokémon match");
        });

        await getByRole("button", {name: "Reset filter"}).click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
            expect(container.querySelector("[data-testid='filter-chip']")).toBeNull();
        });
    });

    it("should hand keyboard focus to the other navigator arrow when one reaches the end", async () => {
        await page.viewport(390, 844);
        const {getByRole, container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });
        await getByRole("button", {name: "Ivysaur #002"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Ivysaur")).not.toBeNull();
        });

        const prev = getByRole("button", {name: "Previous Pokémon"}).element() as HTMLButtonElement;
        const next = getByRole("button", {name: "Next Pokémon"}).element() as HTMLButtonElement;
        prev.focus();
        await userEvent.keyboard("{Enter}");

        // Back at the first Pokémon the previous arrow is disabled, and focus moves on instead of dropping to <body>
        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
            expect(prev.disabled).toBe(true);
            expect(document.activeElement).toBe(next);
        });
    });

    it("should keep focus on the navigator arrow while the next page loads", async () => {
        // Hold page 2's response until the test lets it go, so the loading state can be observed
        let release: () => void = () => undefined;
        const gate = new Promise<void>((resolve) => { release = resolve; });
        worker.use(http.get("/api/v1/pokemon", async ({request}) => {
            if (new URL(request.url).searchParams.get("page") === "2") await gate;
            // Returning nothing falls through to the default handler
        }));

        await page.viewport(375, 812);
        const {getByRole, container} = render(fullHeight(<PokemonPage/>), {}, loader);
        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });
        await getByRole("button", {name: "Wartortle #008"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle")).not.toBeNull();
        });

        const next = getByRole("button", {name: "Next Pokémon"}).element() as HTMLButtonElement;
        next.focus();
        await userEvent.keyboard("{Enter}");

        // While page 2 loads, the arrow isn't treated as an end: it stays enabled and keeps focus
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle")).toBeNull();
        });
        expect(next.disabled).toBe(false);
        expect(document.activeElement).toBe(next);

        release();
        await vi.waitFor(() => {
            expect(activeCry(container, "Blastoise")).not.toBeNull();
        });
        expect(document.activeElement).toBe(next);
    });

    it("should change pokemon when swiping the sprite screen on mobile", async () => {
        await page.viewport(390, 844);
        const {container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        const screen = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='left-screen-container']")!;
        const swipe = (fromX: number, toX: number) => {
            const init = {bubbles: true, isPrimary: true, pointerType: "touch", clientY: 200};
            screen.dispatchEvent(new PointerEvent("pointerdown", {...init, clientX: fromX}));
            screen.dispatchEvent(new PointerEvent("pointerup", {...init, clientX: toX}));
        };

        swipe(300, 100);
        await vi.waitFor(() => {
            expect(activeCry(container, "Ivysaur")).not.toBeNull();
        });

        swipe(100, 300);
        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        // A short drag is a tap, not a swipe
        swipe(200, 180);
        expect(activeCry(container, "Bulbasaur")).not.toBeNull();
    });

    it("should step through Pokémon with the navigator arrows on mobile, rolling over pages and stopping at the ends", async () => {
        await page.viewport(375, 812);
        const {getByRole, container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        const prev = getByRole("button", {name: "Previous Pokémon"});
        const next = getByRole("button", {name: "Next Pokémon"});
        const thumbnails = () => Array.from(container.querySelectorAll("[data-testid='pokedex-mobile-clamshell'] [data-testid='pokemon-list'] button"))
            .map(b => b.getAttribute("aria-label"));

        // At #001 there is nothing before, so only Next works
        expect(prev.element()).toBeDisabled();
        expect(next.element()).toBeEnabled();

        await next.click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Ivysaur")).not.toBeNull();
        });
        expect(prev.element()).toBeEnabled();

        // From the last thumbnail of page 1, Next rolls over to the first Pokémon of page 2, and Previous comes back
        await getByRole("button", {name: "Wartortle #008"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle")).not.toBeNull();
        });
        await next.click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Blastoise")).not.toBeNull();
            expect(thumbnails()).toContain("Blastoise #009");
            expect(thumbnails()).not.toContain("Wartortle #008");
        });
        await prev.click();
        await vi.waitFor(() => {
            expect(thumbnails()).toContain("Wartortle #008");
            expect(activeCry(container, "Blastoise")).toBeNull();
        });
        // Previous selects the Pokémon just before, the last one of page 1, not the page's first
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle"), "Previous from Blastoise #009 selects Wartortle #008").not.toBeNull();
        });

        // At the last Pokémon of the last page, Next is disabled
        await getByRole("button", {name: "Wartortle #008"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Wartortle")).not.toBeNull();
        });
        await next.click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Blastoise")).not.toBeNull();
        });
        await getByRole("button", {name: "Butterfree #012"}).click();
        await vi.waitFor(() => {
            expect(activeCry(container, "Butterfree")).not.toBeNull();
            expect(next.element()).toBeDisabled();
        });
        expect(prev.element()).toBeEnabled();
    });

    it("should not display the navigator arrows on desktop", async () => {
        await page.viewport(1280, 800);
        const {container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        for (const name of ["Previous Pokémon", "Next Pokémon"]) {
            const arrows = container.querySelectorAll<HTMLElement>(`button[aria-label="${name}"]`);
            for (const arrow of Array.from(arrows)) {
                expect(arrow.className).toContain("md:hidden");
                expect(getComputedStyle(arrow).display).toBe("none");
            }
            expect(container.querySelector(`button[aria-label="${name}"]`)).not.toBeVisible();
        }
    });

    it("should keep the D-Pad on desktop and leave it out of the mobile clamshell", async () => {
        for (const [width, height, dpads] of [[1280, 800, 4], [375, 812, 0]] as const) {
            await page.viewport(width, height);
            const {container, unmount} = render(fullHeight(<PokemonPage/>), {}, loader);

            await vi.waitFor(() => {
                expect(container.querySelector("button[aria-label$=\"'s cry\"]")).not.toBeNull();
            });
            expect(container.querySelectorAll("button[aria-label^='D-Pad']").length).toBe(dpads);
            unmount();
        }
    });

    it("should give header buttons, the sprite's cry button and view tabs touch-sized targets on mobile", async () => {
        await page.viewport(375, 812);
        const {getByRole, container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        const targets = [
            getByRole("button", {name: "Refresh Pokemon Data"}),
            getByRole("link", {name: "Pokémon of the Week newsletter"}),
            getByRole("switch"),
            getByRole("button", {name: "Play Bulbasaur's cry"}),
            getByRole("radio", {name: "View Base Stats"}),
            getByRole("radio", {name: "View Evolution Chain"}),
            getByRole("radio", {name: "Filter"}),
        ];
        for (const target of targets) {
            const rect = target.element().getBoundingClientRect();
            expect(rect.height).toBeGreaterThanOrEqual(44);
            expect(rect.width).toBeGreaterThanOrEqual(44);
        }
    });

    it("should label the view tabs with text, not only icons", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        expect(getByRole("radio", {name: "View Base Stats"}).element().textContent).toBe("Stats");
        expect(getByRole("radio", {name: "View Evolution Chain"}).element().textContent).toBe("Evolution");
        expect(getByRole("radio", {name: "Filter"}).element().textContent).toBe("Filter");
    });

    it("should use 16px filter fields on mobile so iOS doesn't zoom in", async () => {
        await page.viewport(375, 812);
        const {getByRole, container} = render(fullHeight(<PokemonPage/>), {}, loader);

        await vi.waitFor(() => {
            expect(activeCry(container, "Bulbasaur")).not.toBeNull();
        });

        await getByRole("radio", {name: "Filter"}).click();
        // At this viewport only the mobile clamshell is rendered.
        const fields = () => container.querySelectorAll("[data-testid='pokedex-mobile-clamshell'] form input, [data-testid='pokedex-mobile-clamshell'] form select");
        await vi.waitFor(() => {
            expect(fields().length).toBe(2);
        });
        for (const field of Array.from(fields())) {
            expect(parseFloat(getComputedStyle(field).fontSize)).toBeGreaterThanOrEqual(16);
        }
    });

    it("should render only the layout for the current viewport, so ids and controls are unique", async () => {
        // One status readout per layout: the hardware controls' LCD on desktop, the header LCD on a phone
        for (const [width, height, visible, absent, statusOwner] of [
            [1280, 800, ".hidden.md\\:grid", "[data-testid='pokedex-mobile-clamshell']", "[data-testid='left-hardware-controls']"],
            [375, 812, "[data-testid='pokedex-mobile-clamshell']", ".hidden.md\\:grid", "[data-testid='mobile-status']"],
        ] as const) {
            await page.viewport(width, height);
            const {getByRole, container, unmount} = render(fullHeight(<PokemonPage/>), {}, loader);

            await vi.waitFor(() => {
                expect(container.querySelector("button[aria-label=\"Play Bulbasaur's cry\"]")).not.toBeNull();
            });
            expect(container.querySelector(visible)).not.toBeNull();
            expect(container.querySelector(absent)).toBeNull();
            const statuses = container.querySelectorAll("[role='status']");
            expect(statuses.length).toBe(1);
            expect(statuses[0].closest(statusOwner)).not.toBeNull();
            expect(statuses[0].textContent).toBe("#001 BULBASAUR");
            expect(container.querySelectorAll("button[aria-label='Refresh Pokemon Data']").length).toBe(1);

            await getByRole("radio", {name: "Filter"}).click();
            await vi.waitFor(() => {
                expect(container.querySelectorAll("#pokemonName").length).toBe(1);
            });
            unmount();
        }
    });

    it("should use light screens in light mode and dark screens in dark mode", async () => {
        const {container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const screen = container.querySelector<HTMLElement>("[data-testid='right-screen-container']")!;
        const brightness = () => {
            const [r, g, b] = getComputedStyle(screen).backgroundColor.match(/\d+(\.\d+)?/g)!.map(Number);
            return (r + g + b) / 3;
        };

        document.documentElement.classList.remove("dark");
        expect(brightness()).toBeGreaterThan(200);

        document.documentElement.classList.add("dark");
        try {
            expect(brightness()).toBeLessThan(60);
        } finally {
            document.documentElement.classList.remove("dark");
        }
    });

    it("should play the cry from a real, keyboard-reachable button on the sprite", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const sprite = getByRole("button", {name: "Play Bulbasaur's cry"});
        expect(sprite.element().tagName).toBe("BUTTON");
        expect(sprite.element().querySelector("img")).not.toBeNull();
    });

    it("should select base stats when clicking red pill button and not toggle away when already selected", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const redBtn = getByRole("radio", {name: "View Base Stats"});
        const cyanBtn = getByRole("radio", {name: "View Evolution Chain"});
        expect(redBtn).toBeTruthy();

        // Clicking Base Stats while already selected keeps it selected
        await redBtn.click();
        expect(redBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(cyanBtn.element().getAttribute("aria-checked")).toBe("false");

        // Switch to Evolutions first
        await cyanBtn.click();
        await vi.waitFor(() => {
            expect(cyanBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(redBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Click Base Stats to switch back
        await redBtn.click();
        await vi.waitFor(() => {
            expect(redBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(cyanBtn.element().getAttribute("aria-checked")).toBe("false");
        });
    });

    it("should select evolution chain when clicking cyan pill button and not toggle away when already selected", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const cyanBtn = getByRole("radio", {name: "View Evolution Chain"});
        const redBtn = getByRole("radio", {name: "View Base Stats"});
        expect(cyanBtn).toBeTruthy();

        await cyanBtn.click();

        await vi.waitFor(() => {
            expect(cyanBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(redBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Clicking Evolution Chain while already selected keeps it selected
        await cyanBtn.click();
        expect(cyanBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(redBtn.element().getAttribute("aria-checked")).toBe("false");
    });

    it("should support arrow key navigation across the radiogroup", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const statsBtn = getByRole("radio", {name: "View Base Stats"});
        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});

        expect(statsBtn.element().getAttribute("aria-checked")).toBe("true");

        // Dispatch ArrowRight from stats -> evolutions
        statsBtn.element().dispatchEvent(new KeyboardEvent("keydown", {key: "ArrowRight", bubbles: true}));

        await vi.waitFor(() => {
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(statsBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Dispatch ArrowRight from evolutions -> filter
        evolutionsBtn.element().dispatchEvent(new KeyboardEvent("keydown", {key: "ArrowRight", bubbles: true}));

        await vi.waitFor(() => {
            const filterBtn = getByRole("radio", {name: "Filter"});
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Dispatch ArrowLeft from filter -> evolutions
        const activeFilterBtn = getByRole("radio", {name: "Filter"});
        activeFilterBtn.element().dispatchEvent(new KeyboardEvent("keydown", {key: "ArrowLeft", bubbles: true}));

        await vi.waitFor(() => {
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
        });
    });

    it("should move focus and roving tabIndex with arrow keys in both wrap directions", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const statsBtn = getByRole("radio", {name: "View Base Stats"});
        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
        const filterBtn = getByRole("radio", {name: "Filter"});

        await statsBtn.click();
        await userEvent.keyboard("{ArrowRight}");

        await vi.waitFor(() => {
            expect(document.activeElement?.getAttribute("aria-label")).toBe("View Evolution Chain");
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(evolutionsBtn.element().getAttribute("tabindex")).toBe("0");
            expect(statsBtn.element().getAttribute("tabindex")).toBe("-1");
        });

        await userEvent.keyboard("{ArrowRight}");

        await vi.waitFor(() => {
            expect(document.activeElement?.getAttribute("aria-label")).toBe("Filter");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(filterBtn.element().getAttribute("tabindex")).toBe("0");
            expect(evolutionsBtn.element().getAttribute("tabindex")).toBe("-1");
        });

        // Wrap forward: Filter -> Base Stats
        await userEvent.keyboard("{ArrowRight}");

        await vi.waitFor(() => {
            expect(document.activeElement?.getAttribute("aria-label")).toBe("View Base Stats");
            expect(statsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(statsBtn.element().getAttribute("tabindex")).toBe("0");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Wrap backward: Base Stats -> Filter
        await userEvent.keyboard("{ArrowLeft}");

        await vi.waitFor(() => {
            expect(document.activeElement?.getAttribute("aria-label")).toBe("Filter");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(statsBtn.element().getAttribute("aria-checked")).toBe("false");
            expect(container.textContent).toContain("Filter Pokemon");
        });
    });

    it("should keep the checked radio selected when pressing Enter or Space on it", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const statsBtn = getByRole("radio", {name: "View Base Stats"});
        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
        const filterBtn = getByRole("radio", {name: "Filter"});

        await statsBtn.click();
        await userEvent.keyboard("{Enter}");
        await userEvent.keyboard(" ");
        expect(statsBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("false");

        await filterBtn.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Filter Pokemon");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
        });

        await filterBtn.click();
        await userEvent.keyboard("{Enter}");
        await userEvent.keyboard(" ");
        expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
        expect(statsBtn.element().getAttribute("aria-checked")).toBe("false");
        expect(container.textContent).toContain("Filter Pokemon");
    });

    it("should restore Evolution Chain selection when Filter is closed from Evolutions", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
        const filterBtn = getByRole("radio", {name: "Filter"});

        await evolutionsBtn.click();
        await vi.waitFor(() => {
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(container.textContent).toContain("Evolution Line");
        });

        await filterBtn.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Filter Pokemon");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("false");
        });

        // Closing by selecting the Evolution Chain radio restores Evolutions
        await evolutionsBtn.click();
        await vi.waitFor(() => {
            expect(evolutionsBtn.element().getAttribute("aria-checked")).toBe("true");
            expect(filterBtn.element().getAttribute("aria-checked")).toBe("false");
            expect(container.textContent).toContain("Evolution Line");
            expect(container.textContent).not.toContain("Filter Pokemon");
        });
    });

    it("should select pokemon when clicking on an evolution item in the Evolution Chain view", async () => {
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        // Switch to Evolution Chain view
        const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
        await evolutionsBtn.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Evolution Line");
        });

        const ivysaurEvolutionItem = getByRole("button", {name: "Ivysaur (ID: #2)"});
        await ivysaurEvolutionItem.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#002 IVYSAUR");
        });
    });

    describe("Desktop Layout & Chassis Height Invariance (Layout-wrapped)", () => {
        function renderPokemonPageWithLayout(initialPath = "/pokemon/stats") {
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
                            children: [
                                {
                                    path: "stats",
                                    element: <PokemonDetails/>
                                },
                                {
                                    path: "evolutions",
                                    loader: evolutionChainLoader(queryClient),
                                    element: <EvolutionChainSummary/>
                                }
                            ]
                        }
                    ]
                }
            ], {initialEntries: [initialPath]});

            return VBRRender(
                <DarkModeProvider>
                    <QueryClientProvider client={queryClient}>
                        <RouterProvider router={router}/>
                    </QueryClientProvider>
                </DarkModeProvider>
            );
        }

        it("should keep each view tab's icon and label inside its button on narrow and wide desktops", async () => {
            // 768–1150px wide used to give each tab 54–88px, and "Evolution" spilled over its neighbours
            for (const [width, height] of [[768, 700], [900, 700], [1024, 640], [1280, 800]]) {
                await page.viewport(width, height);
                const {container, unmount} = renderPokemonPageWithLayout("/pokemon/stats");

                await vi.waitFor(() => {
                    expect(container.textContent).toContain("Active Pokemon");
                });

                const tabs = Array.from(container.querySelectorAll<HTMLElement>("[role='radiogroup'] [role='radio']"));
                expect(tabs).toHaveLength(3);
                for (const tab of tabs) {
                    const box = tab.getBoundingClientRect();
                    for (const part of Array.from(tab.children)) {
                        const rect = part.getBoundingClientRect();
                        if (rect.width === 0) continue; // the filter dot is positioned on the corner on purpose
                        if (part.classList.contains("absolute")) continue;
                        expect(rect.left, `${tab.getAttribute("aria-label")} at ${width}px`).toBeGreaterThanOrEqual(box.left);
                        expect(rect.right, `${tab.getAttribute("aria-label")} at ${width}px`).toBeLessThanOrEqual(box.right);
                    }
                }
                unmount();
            }
        });

        it("should maintain constant chassis and right screen height when toggling stats, evolutions, and filter at 1280x800", async () => {
            await page.viewport(1280, 800);
            const {getByRole, container} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Active Pokemon");
                expect(container.textContent).toContain("Base Stats");
            });

            const chassis = container.querySelector("[data-testid='pokedex-chassis']") as HTMLElement;
            const rightScreen = container.querySelector("[data-testid='right-screen-container']") as HTMLElement;
            expect(chassis).not.toBeNull();
            expect(rightScreen).not.toBeNull();

            // 1. Measure Base Stats view dimensions
            const statsChassisRect = chassis.getBoundingClientRect();
            const statsRightScreenRect = rightScreen.getBoundingClientRect();

            expect(statsChassisRect.height).toBeGreaterThan(500);
            expect(statsRightScreenRect.height).toBeGreaterThan(200);

            // 2. Switch to Evolution Chain view
            const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
            await evolutionsBtn.click();

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Evolution Line");
            });

            const evolutionsChassisRect = chassis.getBoundingClientRect();
            const evolutionsRightScreenRect = rightScreen.getBoundingClientRect();

            // Height must remain invariant across view switch
            expect(evolutionsChassisRect.height).toBeCloseTo(statsChassisRect.height, 1);
            expect(evolutionsRightScreenRect.height).toBeCloseTo(statsRightScreenRect.height, 1);

            // 3. Switch to Filter view
            const filterBtn = getByRole("radio", {name: /Filter/});
            await filterBtn.click();

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Filter Pokemon");
            });

            const filterChassisRect = chassis.getBoundingClientRect();
            const filterRightScreenRect = rightScreen.getBoundingClientRect();

            // Height must remain invariant across filter view switch
            expect(filterChassisRect.height).toBeCloseTo(statsChassisRect.height, 1);
            expect(filterRightScreenRect.height).toBeCloseTo(statsRightScreenRect.height, 1);
        });

        it("should maintain constant chassis and right screen height when switching views at 1024x700", async () => {
            await page.viewport(1024, 700);
            const {getByRole, container} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Active Pokemon");
                expect(container.textContent).toContain("Base Stats");
            });

            const chassis = container.querySelector("[data-testid='pokedex-chassis']") as HTMLElement;
            const rightScreen = container.querySelector("[data-testid='right-screen-container']") as HTMLElement;
            expect(chassis).not.toBeNull();
            expect(rightScreen).not.toBeNull();

            const statsChassisHeight = chassis.getBoundingClientRect().height;
            const statsRightScreenHeight = rightScreen.getBoundingClientRect().height;

            // Switch to Evolution Chain view
            const evolutionsBtn = getByRole("radio", {name: "View Evolution Chain"});
            await evolutionsBtn.click();

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Evolution Line");
            });

            const evolutionsChassisHeight = chassis.getBoundingClientRect().height;
            const evolutionsRightScreenHeight = rightScreen.getBoundingClientRect().height;

            expect(evolutionsChassisHeight).toBeCloseTo(statsChassisHeight, 1);
            expect(evolutionsRightScreenHeight).toBeCloseTo(statsRightScreenHeight, 1);

            // Switch to Filter view
            const filterBtn = getByRole("radio", {name: /Filter/});
            await filterBtn.click();

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Filter Pokemon");
            });

            const filterChassisHeight = chassis.getBoundingClientRect().height;
            const filterRightScreenHeight = rightScreen.getBoundingClientRect().height;

            expect(filterChassisHeight).toBeCloseTo(statsChassisHeight, 1);
            expect(filterRightScreenHeight).toBeCloseTo(statsRightScreenHeight, 1);
        });

        it("should fit short desktop windows, squat ones (501–579px tall) included, with the D-pad on screen", async () => {
            for (const [width, height] of [[1024, 640], [800, 560], [768, 501]]) {
                await page.viewport(width, height);
                const {getByRole, container, unmount} = renderPokemonPageWithLayout("/pokemon/stats");

                await vi.waitFor(() => {
                    expect(container.textContent).toContain("Active Pokemon");
                });

                // The frame fits the window: there is no 580px floor any more
                const chassis = container.querySelector("[data-testid='pokedex-chassis']") as HTMLElement;
                expect(chassis).not.toBeNull();
                expect(chassis.getBoundingClientRect().bottom, `${width}x${height}`).toBeLessThanOrEqual(height);

                // The D-pad stays inside the viewport vertically
                for (const name of ["D-Pad Up", "D-Pad Down"]) {
                    const rect = getByRole("button", {name}).element().getBoundingClientRect();
                    expect(rect.top, `${name} at ${width}x${height}`).toBeGreaterThanOrEqual(0);
                    expect(rect.bottom, `${name} at ${width}x${height}`).toBeLessThanOrEqual(height);
                }

                expect(getByRole("button", {name: "Close Base Stats"})).toBeTruthy();
                unmount();
            }
        });

        it("should keep the stat chart inside its panel, below the chips, with 12–20px labels on desktops", async () => {
            for (const [width, height] of [[1024, 640], [1280, 720], [1920, 1080]]) {
                await page.viewport(width, height);
                const {container, unmount} = renderPokemonPageWithLayout("/pokemon/stats");

                await vi.waitFor(() => {
                    expect(container.querySelector("[data-testid='stat-shape']")).not.toBeNull();
                });

                const svg = container.querySelector<SVGSVGElement>("[data-testid='stat-hexagon']")!;
                const chart = svg.getBoundingClientRect();
                const panel = svg.parentElement!.getBoundingClientRect();
                const chips = svg.closest("section")!.children[1].getBoundingClientRect();
                expect(chart.top).toBeGreaterThanOrEqual(panel.top);
                expect(chart.bottom).toBeLessThanOrEqual(panel.bottom);
                expect(chart.top).toBeGreaterThanOrEqual(chips.bottom);

                // Labels are 14 viewBox units; the chart's scale sets their drawn size.
                const [, , viewWidth, viewHeight] = svg.getAttribute("viewBox")!.split(" ").map(Number);
                const labelPx = 14 * Math.min(chart.width / viewWidth, chart.height / viewHeight);
                expect(labelPx).toBeGreaterThanOrEqual(12);
                expect(labelPx).toBeLessThanOrEqual(20);
                unmount();
            }
        });

        it("should keep the page still on mobile and scroll the right screen inside, with no sideways overflow", async () => {
            const mobileViewports = [
                {width: 320, height: 568, name: "iPhone SE (1st gen)"},
                {width: 375, height: 667, name: "iPhone SE"},
                {width: 390, height: 844, name: "iPhone 12/13/14/15"},
                {width: 412, height: 915, name: "Android Pixel/Galaxy"}
            ];

            for (const vp of mobileViewports) {
                await page.viewport(vp.width, vp.height);
                const {container, unmount} = renderPokemonPageWithLayout("/pokemon/stats");

                await vi.waitFor(() => {
                    expect(activeCry(container, "Bulbasaur")).not.toBeNull();
                    expect(container.textContent).toContain("Speed");
                });

                const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
                const rightScreen = clamshell.querySelector<HTMLElement>("[data-testid='right-screen-container']")!;

                // The page is one viewport tall; the stats scroll inside the right screen when they need to
                expect(document.documentElement.scrollHeight, vp.name).toBeLessThanOrEqual(vp.height);
                expect(getComputedStyle(rightScreen).overflowY).toBe("auto");
                const chassis = container.querySelector<HTMLElement>("[data-testid='pokedex-chassis']")!;
                expect(chassis.getBoundingClientRect().bottom, vp.name).toBeLessThanOrEqual(vp.height);

                // Nothing pushes the page sideways
                expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(vp.width);

                // The trait chips wrap instead of scrolling sideways, so each one is in view of the screen's
                // vertical scroll, with no hidden-scrollbar row to swipe
                const weight = Array.from(rightScreen.querySelectorAll("span"))
                    .find(el => el.textContent?.startsWith("Weight:"))!;
                const chipRow = weight.parentElement!;
                expect(getComputedStyle(chipRow).flexWrap, vp.name).toBe("wrap");
                expect(chipRow.scrollWidth, vp.name).toBeLessThanOrEqual(chipRow.clientWidth);
                for (const chip of chipRow.children) {
                    expect(chip.getBoundingClientRect().right, `${vp.name}: ${chip.textContent}`)
                        .toBeLessThanOrEqual(chipRow.getBoundingClientRect().right + 1);
                }
                unmount();
            }
        });

        it("should keep every evolution stage visible at 320px", async () => {
            await page.viewport(320, 568);
            const {container} = renderPokemonPageWithLayout("/pokemon/evolutions");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Evolution Line");
                expect(container.querySelectorAll("[data-testid='pokedex-mobile-clamshell'] [data-testid='chain-item']").length).toBe(3);
            });

            const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
            const screen = clamshell.querySelector<HTMLElement>("[data-testid='right-screen-container']")!.getBoundingClientRect();
            for (const item of Array.from(clamshell.querySelectorAll<HTMLElement>("[data-testid='chain-item']"))) {
                const rect = item.getBoundingClientRect();
                expect(rect.left).toBeGreaterThanOrEqual(screen.left);
                expect(rect.right).toBeLessThanOrEqual(screen.right);
            }
        });

        it("should draw the sprite larger than its 96px source on a phone", async () => {
            await page.viewport(375, 812);
            const {container} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(activeCry(container, "Bulbasaur")).not.toBeNull();
            });

            const sprite = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] button[aria-label$=\"cry\"] img")!;
            expect(sprite).not.toBeNull();
            // The thumbnail strip overflows sideways; its scrollbar must take no height, or a classic 15px bar (macOS
            // with a mouse attached) shrinks the sprite to 130px
            const strip = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='pokemon-list']")!;
            expect(strip.scrollWidth).toBeGreaterThan(strip.clientWidth);
            expect(strip.offsetHeight).toBe(strip.clientHeight);
            await vi.waitFor(() => {
                // The upper lid takes 2/5 of the clamshell, and the compact summary header and 56px navigator leave
                // the sprite about 1.5x its 96px source (145px measured)
                expect(sprite.getBoundingClientRect().height).toBeGreaterThanOrEqual(140);
            });
        });

        it("should keep the right screen the same height across views on a phone", async () => {
            await page.viewport(375, 812);
            const {container, getByRole} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Speed");
            });

            const screenHeight = () => container
                .querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='right-screen-container']")!
                .getBoundingClientRect().height;
            const statsHeight = screenHeight();

            await getByRole("radio", {name: "View Evolution Chain"}).click();
            await vi.waitFor(() => {
                expect(container.textContent).toContain("Evolution Line");
            });
            expect(screenHeight()).toBeCloseTo(statsHeight, 0);

            await getByRole("radio", {name: "Filter"}).click();
            await vi.waitFor(() => {
                expect(container.textContent).toContain("Filter Pokemon");
            });
            expect(screenHeight()).toBeCloseTo(statsHeight, 0);
        });

        it("should lay a three-stage evolution out in a row inside the screen at 375px", async () => {
            await page.viewport(375, 812);
            const {container} = renderPokemonPageWithLayout("/pokemon/evolutions");

            await vi.waitFor(() => {
                expect(container.querySelectorAll("[data-testid='pokedex-mobile-clamshell'] [data-testid='chain-item']").length).toBe(3);
            });

            const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
            const pipeline = clamshell.querySelector<HTMLElement>("[data-testid='evolution-pipeline']")!;
            expect(getComputedStyle(pipeline).flexDirection).toBe("row");

            const screen = clamshell.querySelector<HTMLElement>("[data-testid='right-screen-container']")!.getBoundingClientRect();
            for (const item of Array.from(clamshell.querySelectorAll<HTMLElement>("[data-testid='chain-item']"))) {
                const rect = item.getBoundingClientRect();
                expect(rect.left).toBeGreaterThanOrEqual(screen.left);
                expect(rect.right).toBeLessThanOrEqual(screen.right);
            }
        });

        it("should keep the clamshell, with the thumbnails and view tabs on screen, in phone landscape", async () => {
            await page.viewport(812, 375);
            const {container, getByRole} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(activeCry(container, "Bulbasaur")).not.toBeNull();
            });

            // The desktop two-screen grid needs more height than a phone in landscape has
            const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
            expect(clamshell.offsetParent).not.toBeNull();

            const targets = [
                getByRole("button", {name: "Ivysaur #002"}).element(),
                getByRole("radio", {name: "View Base Stats"}).element(),
            ];
            for (const target of targets) {
                expect(target.getBoundingClientRect().bottom).toBeLessThanOrEqual(375);
            }

            // Two equal halves side by side: sprite screen and thumbnails | info screen and view strip
            const upper = clamshell.querySelector<HTMLElement>("[data-testid='clamshell-upper']")!.getBoundingClientRect();
            const lower = clamshell.querySelector<HTMLElement>("[data-testid='clamshell-lower']")!.getBoundingClientRect();
            expect(upper.width).toBeCloseTo(lower.width, 0);
            expect(lower.left).toBeGreaterThanOrEqual(upper.right);
        });
    });
});
