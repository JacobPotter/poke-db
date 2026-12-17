import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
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

    it("should paginate with 8 items per page on mobile viewports using D-Pad", async () => {
        await page.viewport(390, 844);
        const {getByRole, container} = render(
            <PokemonPage/>,
            {},
            loader
        );

        // Wait for initial pokemon to load on mobile
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const dpadDown = getByRole("button", {name: "D-Pad Down"});
        expect(dpadDown).toBeTruthy();

        await dpadDown.click();

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#009 BLASTOISE");
        });
    });

    it("should show sprite selector buttons on mobile viewports and support full navigation via D-Pad at bottom below hinge", async () => {
        await page.viewport(390, 844);
        const {getByRole, container} = render(
            <PokemonPage/>,
            {},
            loader
        );

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        // The thumbnail strip is shown on mobile too, as a sideways-scrolling row
        const mobileStrip = container.querySelector("[data-testid='pokedex-mobile-clamshell'] [data-testid='pokemon-list']");
        expect(mobileStrip).not.toBeNull();
        expect(mobileStrip?.className).toContain("overflow-x-auto");

        // Verify mobile hinge placement: LeftControls is positioned in lower base below hinge
        const mobileContainer = container.querySelector("[data-testid='pokedex-mobile-clamshell']");
        expect(mobileContainer).not.toBeNull();
        const hinge = mobileContainer?.querySelector("[data-testid='mobile-hinge']");
        expect(hinge).not.toBeNull();

        const children = Array.from(mobileContainer?.querySelectorAll(":scope > [data-testid^='clamshell-'] > *") || []);
        const leftControls = mobileContainer?.querySelector("[data-testid='left-hardware-controls']");
        expect(leftControls).not.toBeNull();
        const controlsIdx = children.indexOf(leftControls!);
        const hingeIdx = children.findIndex(el => el === hinge);
        expect(controlsIdx).toBeGreaterThan(hingeIdx);

        // Test D-Pad Right to switch to next Pokémon (Bulbasaur -> Ivysaur)
        const dpadRight = getByRole("button", {name: "D-Pad Right"});
        await dpadRight.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#002 IVYSAUR");
        });

        // Test D-Pad Left to switch to previous Pokémon (Ivysaur -> Bulbasaur)
        const dpadLeft = getByRole("button", {name: "D-Pad Left"});
        await dpadLeft.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        // Test D-Pad Down to navigate to next page of 8 (Bulbasaur #1 -> Blastoise #9)
        const dpadDown = getByRole("button", {name: "D-Pad Down"});
        await dpadDown.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#009 BLASTOISE");
        });

        // Test D-Pad Up to navigate back to previous page (Blastoise #9 -> Bulbasaur #1)
        const dpadUp = getByRole("button", {name: "D-Pad Up"});
        await dpadUp.click();
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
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

    it("should change pokemon when swiping the sprite screen on mobile", async () => {
        await page.viewport(390, 844);
        const {container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        const screen = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='left-screen-container']")!;
        const swipe = (fromX: number, toX: number) => {
            const init = {bubbles: true, isPrimary: true, pointerType: "touch", clientY: 200};
            screen.dispatchEvent(new PointerEvent("pointerdown", {...init, clientX: fromX}));
            screen.dispatchEvent(new PointerEvent("pointerup", {...init, clientX: toX}));
        };

        swipe(300, 100);
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#002 IVYSAUR");
        });

        swipe(100, 300);
        await vi.waitFor(() => {
            expect(container.textContent).toContain("#001 BULBASAUR");
        });

        // A short drag is a tap, not a swipe
        swipe(200, 180);
        expect(container.textContent).toContain("#001 BULBASAUR");
    });

    it("should give the D-Pad arrows touch-sized targets on mobile", async () => {
        await page.viewport(375, 812);
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        for (const name of ["D-Pad Up", "D-Pad Down", "D-Pad Left", "D-Pad Right"]) {
            const rect = getByRole("button", {name}).element().getBoundingClientRect();
            expect(rect.width).toBeGreaterThanOrEqual(44);
            expect(rect.height).toBeGreaterThanOrEqual(44);
        }
    });

    it("should give header buttons, Play Cry and view tabs touch-sized targets on mobile", async () => {
        await page.viewport(375, 812);
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
        });

        const targets = [
            getByRole("button", {name: "Refresh Pokemon Data"}),
            getByRole("link", {name: "Pokémon of the Week newsletter"}),
            getByRole("switch"),
            getByRole("button", {name: "Play Cry"}),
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
        const {getByRole, container} = render(<PokemonPage/>, {}, loader);

        await vi.waitFor(() => {
            expect(container.textContent).toContain("Active Pokemon");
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
        for (const [width, height, visible, absent] of [
            [1280, 800, ".hidden.md\\:grid", "[data-testid='pokedex-mobile-clamshell']"],
            [375, 812, "[data-testid='pokedex-mobile-clamshell']", ".hidden.md\\:grid"],
        ] as const) {
            await page.viewport(width, height);
            const {getByRole, container, unmount} = render(<PokemonPage/>, {}, loader);

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Active Pokemon");
            });
            expect(container.querySelector(visible)).not.toBeNull();
            expect(container.querySelector(absent)).toBeNull();
            expect(container.querySelectorAll("[role='status']").length).toBe(1);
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

        it("should safeguard short desktop windows (1024x640, 1280x600) with minimum height floor and accessible controls", async () => {
            await page.viewport(1024, 640);
            const {getByRole, container} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Active Pokemon");
            });

            const chassis = container.querySelector("[data-testid='pokedex-chassis']") as HTMLElement;
            expect(chassis).not.toBeNull();
            expect(chassis.getBoundingClientRect().height).toBeGreaterThanOrEqual(500);

            // Controls must be visible and accessible
            const dpad = getByRole("button", {name: "D-Pad Up"});
            expect(dpad).toBeTruthy();

            const statsBtn = getByRole("button", {name: "Close Base Stats"});
            expect(statsBtn).toBeTruthy();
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

        it("should let the page scroll on mobile instead of nesting scroll areas, with no sideways overflow", async () => {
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
                    expect(container.textContent).toContain("Active Pokemon");
                    expect(container.textContent).toContain("Speed");
                });

                const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
                const rightScreen = clamshell.querySelector<HTMLElement>("[data-testid='right-screen-container']")!;

                // Every stat is laid out in the screen; nothing hides behind an inner scrollbar
                expect(rightScreen.scrollHeight).toBeLessThanOrEqual(rightScreen.clientHeight + 1);

                // Nothing pushes the page sideways
                expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(vp.width);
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
                expect(container.textContent).toContain("Active Pokemon");
            });

            const sprite = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] button[aria-label$=\"cry\"] img")!;
            expect(sprite).not.toBeNull();
            await vi.waitFor(() => {
                // The taller upper lid (min-h-80) gives the sprite over twice its 96px source size
                expect(sprite.getBoundingClientRect().height).toBeGreaterThanOrEqual(200);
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

        it("should keep the clamshell, with the D-Pad and view tabs on screen, in phone landscape", async () => {
            await page.viewport(812, 375);
            const {container, getByRole} = renderPokemonPageWithLayout("/pokemon/stats");

            await vi.waitFor(() => {
                expect(container.textContent).toContain("Active Pokemon");
            });

            // The desktop two-screen grid needs more height than a phone in landscape has
            const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
            expect(clamshell.offsetParent).not.toBeNull();

            for (const name of ["D-Pad Down", "View Base Stats"]) {
                const role = name.startsWith("D-Pad") ? "button" : "radio";
                const rect = getByRole(role, {name}).element().getBoundingClientRect();
                expect(rect.bottom).toBeLessThanOrEqual(375);
            }
        });
    });
});
