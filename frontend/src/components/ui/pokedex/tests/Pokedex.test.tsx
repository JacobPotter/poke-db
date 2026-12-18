import {describe, expect, it, vi} from "vitest";
import {render} from "vitest-browser-react";
import {page} from "@vitest/browser/context";
import Pokedex from "../Pokedex.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";

describe("Pokedex", () => {
    it("should render full Pokédex chassis with screens and hardware controls on desktop", async () => {
        const mockUp = vi.fn();
        const mockDown = vi.fn();
        const mockLeft = vi.fn();
        const mockRight = vi.fn();
        const mockBlackButton = vi.fn();

        // The hardware controls are desktop-only: the phone clamshell leaves them out
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
        try {
        const {getByRole, getByText, getByTestId} = render(
            <DarkModeProvider>
                {/* Layout gives the Pokédex one viewport of height */}
                <div className="h-dvh">
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div data-testid="left-content">Pokemon Summary</div>
                    </Pokedex.LeftScreen>
                    <Pokedex.LeftControls
                        dpad={{
                            onUp: mockUp,
                            onDown: mockDown,
                            onLeft: mockLeft,
                            onRight: mockRight
                        }}
                        statusText="#001 BULBASAUR"
                        statusLabel="Active Pokemon"
                        onBlackButtonClick={mockBlackButton}
                        blackButtonLabel="Play Cry"
                    />
                    <Pokedex.RightScreen>
                        <div data-testid="right-content">Pokemon List</div>
                    </Pokedex.RightScreen>
                    <Pokedex.TabButtons>
                        <Pokedex.TabButton type="info" label="Summary"/>
                        <Pokedex.TabButton type="details" label="Details"/>
                    </Pokedex.TabButtons>
                    <Pokedex.KeyboardButtons>
                        <Pokedex.DualPillVents/>
                        <Pokedex.KeyboardButton variant="silver">Prev</Pokedex.KeyboardButton>
                        <Pokedex.KeyboardButton variant="dial" ariaLabel="Filter Toggle">Action</Pokedex.KeyboardButton>
                        <Pokedex.KeyboardButton variant="silver">Next</Pokedex.KeyboardButton>
                    </Pokedex.KeyboardButtons>
                </Pokedex>
                </div>
            </DarkModeProvider>
        );

        expect(getByTestId("left-content")).not.toBeNull();
        expect(getByTestId("right-content")).not.toBeNull();
        expect(getByTestId("left-hardware-controls")).not.toBeNull();
        expect(getByTestId("dual-pill-vents")).not.toBeNull();
        expect(getByText("#001 BULBASAUR")).not.toBeNull();

        // Test D-pad buttons
        const upButton = getByRole("button", {name: "D-Pad Up"});
        await upButton.click();
        expect(mockUp).toHaveBeenCalled();

        const leftButton = getByRole("button", {name: "D-Pad Left"});
        await leftButton.click();
        expect(mockLeft).toHaveBeenCalled();

        // Test Black Action Button
        const blackBtn = getByRole("button", {name: "Play Cry"});
        await blackBtn.click();
        expect(mockBlackButton).toHaveBeenCalled();
        } finally {
            await page.viewport(originalWidth, originalHeight);
        }
    });

    it("should render screen containers with trimmed height classes and scroll bounds", () => {
        const {container} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div>Left Child</div>
                    </Pokedex.LeftScreen>
                    <Pokedex.RightScreen size="large">
                        <div>Right Child</div>
                    </Pokedex.RightScreen>
                </Pokedex>
            </DarkModeProvider>
        );

        // The Pokédex fills the height Layout gives it at every size
        const root = container.querySelector(".max-w-full");
        expect(root).not.toBeNull();
        const rootClasses = root!.className.split(" ");
        expect(rootClasses).toContain("w-full");
        expect(rootClasses).toContain("h-full");
        expect(rootClasses).toContain("min-h-0");

        const chassis = container.querySelector("[data-testid='pokedex-chassis']");
        expect(chassis).not.toBeNull();
        const chassisClasses = chassis!.className.split(" ");
        expect(chassisClasses).toContain("w-full");
        expect(chassisClasses).toContain("md:h-full");
        expect(chassisClasses).toContain("flex-grow");
        expect(chassisClasses).toContain("basis-0");
        expect(chassisClasses).toContain("min-h-0");

        // LeftScreen housing: no fixed height, it flexes with its lid (mobile) or column (md up)
        const leftScreenHousing = container.querySelector("[data-testid='left-screen-container'] > div");
        expect(leftScreenHousing).not.toBeNull();
        const housingClasses = leftScreenHousing!.className.split(" ");
        expect(housingClasses).toContain("min-h-0");
        expect(housingClasses).toContain("md:h-full");
        expect(leftScreenHousing!.className).not.toMatch(/min-h-(80|96|\[)/);

        // RightScreen: flexes into the room it is given and scrolls inside at every size
        const rightScreenContainer = container.querySelector("[data-testid='right-screen-container']");
        expect(rightScreenContainer).not.toBeNull();
        const rightClasses = rightScreenContainer!.className.split(" ");
        expect(rightClasses).toContain("min-h-0");
        expect(rightClasses).toContain("overflow-y-auto");
        expect(rightClasses).toContain("overscroll-contain");
        expect(rightClasses).toContain("flex-1");
        expect(rightScreenContainer!.className).not.toContain("min-h-[27rem]");

        // Both scroll areas are named regions, since they become focus stops when they overflow
        expect(rightScreenContainer!.getAttribute("role")).toBe("region");
        expect(rightScreenContainer!.getAttribute("aria-label")).toBeTruthy();
        const leftViewport = leftScreenHousing!.querySelector("[role='region']");
        expect(leftViewport?.className).toContain("overscroll-contain");
        expect(leftViewport?.getAttribute("aria-label")).toBeTruthy();
    });

    it("should constrain height and enable internal scrolling when rendering tall content on desktop", async () => {
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
        try {
        const {container} = render(
            <DarkModeProvider>
                {/* Layout bounds the Pokédex to the viewport from md up */}
                <div className="h-[700px]">
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div data-testid="tall-left-content" className="min-h-[1200px]">
                            Tall Left Content
                        </div>
                    </Pokedex.LeftScreen>
                    <Pokedex.RightScreen size="large">
                        <div data-testid="tall-right-content" className="min-h-[1200px]">
                            Tall Right Content
                        </div>
                    </Pokedex.RightScreen>
                </Pokedex>
                </div>
            </DarkModeProvider>
        );

        // Find the visible left housing (desktop/mobile responsive DOM branches)
        const leftHousings = Array.from(container.querySelectorAll<HTMLElement>("[data-testid='left-screen-container'] > div"));
        const leftHousing = leftHousings.find(el => el.offsetParent !== null);
        expect(leftHousing).not.toBeUndefined();

        const leftInnerViewport = leftHousing!.querySelector("div.overflow-y-auto") as HTMLElement;
        expect(leftInnerViewport).not.toBeNull();
        expect(leftInnerViewport.scrollHeight).toBeGreaterThan(leftInnerViewport.clientHeight);

        const rightScreens = Array.from(container.querySelectorAll<HTMLElement>("[data-testid='right-screen-container']"));
        const rightScreen = rightScreens.find(el => el.offsetParent !== null);
        expect(rightScreen).not.toBeUndefined();
        expect(rightScreen!.scrollHeight).toBeGreaterThan(rightScreen!.clientHeight);
        } finally {
            await page.viewport(originalWidth, originalHeight);
        }
    });

    it("should scroll the right screen inside on mobile instead of growing the page", async () => {
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        await page.viewport(375, 812);
        try {
            const {container} = render(
                <DarkModeProvider>
                    {/* Layout gives the Pokédex one viewport of height */}
                    <div className="h-dvh">
                    <Pokedex>
                        <Pokedex.LeftScreen>
                            <div>Left</div>
                        </Pokedex.LeftScreen>
                        <Pokedex.RightScreen size="large">
                            <div className="min-h-[600px]">Tall Right Content</div>
                        </Pokedex.RightScreen>
                    </Pokedex>
                    </div>
                </DarkModeProvider>
            );

            const rightScreen = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell'] [data-testid='right-screen-container']")!;
            expect(rightScreen.getBoundingClientRect().height).toBeLessThan(600);
            expect(rightScreen.scrollHeight).toBeGreaterThan(rightScreen.clientHeight);

            // The chassis stays inside the viewport
            const chassis = container.querySelector<HTMLElement>("[data-testid='pokedex-chassis']")!;
            expect(chassis.getBoundingClientRect().bottom).toBeLessThanOrEqual(812);
        } finally {
            await page.viewport(originalWidth, originalHeight);
        }
    });

    it("should let the left housing flex with the upper lid on mobile, whatever its content", async () => {
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        await page.viewport(390, 844);
        try {
            const {container} = render(
                <DarkModeProvider>
                    {/* Layout gives the Pokédex one viewport of height */}
                    <div className="h-dvh">
                    <Pokedex>
                        <Pokedex.LeftScreen>
                            <div data-testid="short-left-content">Short Left Content</div>
                        </Pokedex.LeftScreen>
                        <Pokedex.RightScreen>
                            <div>Short Right Content</div>
                        </Pokedex.RightScreen>
                    </Pokedex>
                    </div>
                </DarkModeProvider>
            );

            const clamshell = container.querySelector<HTMLElement>("[data-testid='pokedex-mobile-clamshell']")!;
            const upper = clamshell.querySelector<HTMLElement>("[data-testid='clamshell-upper']")!.getBoundingClientRect();
            const lower = clamshell.querySelector<HTMLElement>("[data-testid='clamshell-lower']")!.getBoundingClientRect();
            // In portrait the lids split the clamshell's height 2:3, not by their content
            expect(upper.height / lower.height).toBeCloseTo(2 / 3, 1);

            // The housing fills the upper lid above the hinge, short content or not
            const leftHousing = clamshell.querySelector<HTMLElement>("[data-testid='left-screen-container'] > div")!;
            const hinge = clamshell.querySelector<HTMLElement>("[data-testid='mobile-hinge']")!.getBoundingClientRect();
            const housing = leftHousing.getBoundingClientRect();
            expect(housing.top).toBeCloseTo(upper.top, 0);
            expect(hinge.top - housing.bottom).toBeLessThanOrEqual(8);
            expect(housing.height).toBeGreaterThan(200);
        } finally {
            await page.viewport(originalWidth, originalHeight);
        }
    });

    it("should let a swipe start on the scrolling sprite screen by putting touch-pan-y on the scroll container itself", () => {
        const {container, unmount} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen onSwipeLeft={() => undefined} onSwipeRight={() => undefined}>
                        <div>Sprite</div>
                    </Pokedex.LeftScreen>
                </Pokedex>
            </DarkModeProvider>
        );

        // A scroll container ignores its ancestors' touch-action: without its own pan-y, a sideways touch on the
        // inner screen is taken as a pan and ends in pointercancel, so the swipe never fires.
        const outer = container.querySelector<HTMLElement>("[data-testid='left-screen-container']")!;
        const inner = outer.querySelector<HTMLElement>("[role='region']")!;
        expect(getComputedStyle(inner).overflowY).toBe("auto");
        expect(inner.className.split(" ")).toContain("touch-pan-y");
        expect(getComputedStyle(inner).touchAction).toBe("pan-y");
        expect(outer.className.split(" ")).toContain("touch-pan-y");
        unmount();

        // Without swipe handlers the screen keeps the browser's default touch handling
        const {container: plain} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div>Sprite</div>
                    </Pokedex.LeftScreen>
                </Pokedex>
            </DarkModeProvider>
        );
        const plainInner = plain.querySelector<HTMLElement>("[data-testid='left-screen-container'] [role='region']")!;
        expect(plainInner.className.split(" ")).not.toContain("touch-pan-y");
    });

    it("should render loading state placeholders in trimmed screen containers", () => {
        const {container} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen loading={true}/>
                    <Pokedex.RightScreen loading={true}/>
                </Pokedex>
            </DarkModeProvider>
        );

        expect(container.querySelectorAll(".animate-pulse").length).toBeGreaterThanOrEqual(2);
    });

    it("should render hardware refresh button when onRefresh is provided and trigger callback on click", async () => {
        const mockRefresh = vi.fn();
        const {getByRole} = render(
            <DarkModeProvider>
                {/* Layout gives the Pokédex one viewport of height */}
                <div className="h-dvh">
                <Pokedex onRefresh={mockRefresh} refreshLabel="Refresh Pokemon Data">
                    <Pokedex.LeftScreen>
                        <div>Left Screen</div>
                    </Pokedex.LeftScreen>
                </Pokedex>
                </div>
            </DarkModeProvider>
        );

        const refreshBtns = getByRole("button", {name: "Refresh Pokemon Data"}).elements();
        expect(refreshBtns.length).toBeGreaterThanOrEqual(1);

        const refreshBtn = getByRole("button", {name: "Refresh Pokemon Data"});
        await refreshBtn.click();
        expect(mockRefresh).toHaveBeenCalled();
    });

    it("should position LeftScreen and the TabButtons slider above the mobile hinge, RightScreen and KeyboardButtons below it, and leave LeftControls out on mobile", () => {
        const {container} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div data-testid="left-content">Left Screen</div>
                    </Pokedex.LeftScreen>
                    <Pokedex.LeftControls
                        statusText="#001 BULBASAUR"
                        statusLabel="Active Pokemon"
                    />
                    <Pokedex.RightScreen>
                        <div data-testid="right-content">Right Screen</div>
                    </Pokedex.RightScreen>
                    <Pokedex.TabButtons>
                        <div data-testid="tab-buttons-content">Tab Buttons</div>
                    </Pokedex.TabButtons>
                    <Pokedex.KeyboardButtons>
                        <div data-testid="keyboard-buttons-content">Keyboard Buttons</div>
                    </Pokedex.KeyboardButtons>
                </Pokedex>
            </DarkModeProvider>
        );

        // Verify LeftScreenContainer does not internally contain the mobile hinge
        const leftScreenContainer = container.querySelector("[data-testid='left-screen-container']");
        expect(leftScreenContainer).not.toBeNull();
        expect(leftScreenContainer?.querySelector("[data-testid='mobile-hinge']")).toBeNull();

        // In mobile clamshell flow ([data-testid='pokedex-mobile-clamshell']), verify element sequence
        const mobileContainer = container.querySelector("[data-testid='pokedex-mobile-clamshell']");
        expect(mobileContainer).not.toBeNull();

        const mobileHinge = mobileContainer?.querySelector("[data-testid='mobile-hinge']");
        expect(mobileHinge).not.toBeNull();

        // The clamshell groups its parts into upper/lower lids
        const children = Array.from(mobileContainer?.querySelectorAll(":scope > [data-testid^='clamshell-'] > *") || []);
        const leftScreen = mobileContainer?.querySelector("[data-testid='left-screen-container']");
        const hinge = mobileContainer?.querySelector("[data-testid='mobile-hinge']");
        const rightScreen = mobileContainer?.querySelector("[data-testid='right-screen-container']");
        const keyboardButtons = mobileContainer?.querySelector("[data-testid='keyboard-button-container']");
        const leftControls = mobileContainer?.querySelector("[data-testid='left-hardware-controls']");

        expect(leftScreen).not.toBeNull();
        expect(hinge).not.toBeNull();
        expect(rightScreen).not.toBeNull();
        expect(keyboardButtons).not.toBeNull();
        // The hardware controls stay on desktop: swipe, the thumbnails and the sprite cover them on a phone
        expect(leftControls).toBeNull();
        expect(container.querySelector("[data-testid='left-hardware-controls']")).toBeNull();

        const leftScreenIdx = children.indexOf(leftScreen!);
        const hingeIdx = children.indexOf(hinge!);
        const rightScreenIdx = children.indexOf(rightScreen!);
        const keyboardButtonsIdx = children.indexOf(keyboardButtons!);

        expect(leftScreenIdx).toBeGreaterThanOrEqual(0);
        expect(hingeIdx).toBeGreaterThan(leftScreenIdx);
        expect(rightScreenIdx).toBeGreaterThan(hingeIdx);
        expect(keyboardButtonsIdx).toBeGreaterThan(rightScreenIdx);
        expect(keyboardButtons?.parentElement?.dataset.testid).toBe("clamshell-lower");

        // TabButtons (the thumbnail slider) sit in the upper lid, between the sprite screen and the hinge
        const tabButtonGrid = mobileContainer?.querySelector("[data-testid='tab-button-keypad-grid']");
        expect(tabButtonGrid).not.toBeNull();
        expect(tabButtonGrid?.parentElement?.dataset.testid).toBe("clamshell-upper");
        const tabButtonsIdx = children.indexOf(tabButtonGrid!);
        expect(tabButtonsIdx).toBeGreaterThan(leftScreenIdx);
        expect(hingeIdx).toBeGreaterThan(tabButtonsIdx);
    });

    it("should render full-height desktop hinge on >= md and full-width edge-to-edge mobile hinge on < md", async () => {
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
        const {container} = render(
            <DarkModeProvider>
                <Pokedex>
                    <Pokedex.LeftScreen>
                        <div>Left Screen</div>
                    </Pokedex.LeftScreen>
                    <Pokedex.RightScreen>
                        <div>Right Screen</div>
                    </Pokedex.RightScreen>
                </Pokedex>
            </DarkModeProvider>
        );

        // Verify chassis body has overflow-hidden to cleanly clip full-width/height hinge extensions
        const chassis = container.querySelector("[data-testid='pokedex-chassis']");
        expect(chassis).not.toBeNull();
        expect(chassis?.className).toContain("overflow-hidden");

        // Verify Desktop full-height vertical hinge spine (>= md)
        const desktopHinge = container.querySelector("[data-testid='desktop-hinge']");
        expect(desktopHinge).not.toBeNull();
        expect(desktopHinge?.className).toContain("hidden");
        expect(desktopHinge?.className).toContain("md:flex");
        expect(desktopHinge?.className).toContain("absolute");
        expect(desktopHinge?.className).toContain("top-0");
        expect(desktopHinge?.className).toContain("bottom-0");
        expect(desktopHinge?.className).toContain("left-1/2");
        expect(desktopHinge?.className).toContain("-translate-x-1/2");
        expect(desktopHinge?.className).toContain("border-x-2");
        expect(desktopHinge?.className).toContain("border-slate-950");

        // Verify Desktop hinge has top & bottom metallic brackets and groove dividers
        const desktopHingeChildren = Array.from(desktopHinge?.children || []);
        expect(desktopHingeChildren.length).toBe(3);
        const topBracket = desktopHingeChildren[0];
        const grooves = desktopHingeChildren[1];
        const bottomBracket = desktopHingeChildren[2];

        expect(topBracket?.className).toContain("bg-gradient-to-r");
        expect(topBracket?.className).toContain("border-b");
        expect(bottomBracket?.className).toContain("bg-gradient-to-r");
        expect(bottomBracket?.className).toContain("border-t");
        expect(grooves?.querySelectorAll(".bg-slate-950").length).toBeGreaterThanOrEqual(4);

        // Only one layout is rendered: no mobile hinge on desktop
        expect(container.querySelector("[data-testid='mobile-hinge']")).toBeNull();

        // Switching to a phone viewport swaps in the clamshell and its hinge
        await page.viewport(375, 812);
        await vi.waitFor(() => {
            expect(container.querySelector("[data-testid='mobile-hinge']")).not.toBeNull();
        });
        expect(container.querySelector("[data-testid='desktop-hinge']")).toBeNull();

        // Verify Mobile full-width edge-to-edge horizontal hinge (< md)
        const mobileHinge = container.querySelector("[data-testid='mobile-hinge']");
        expect(mobileHinge).not.toBeNull();
        expect(mobileHinge?.className).toContain("-mx-2");
        expect(mobileHinge?.className).toContain("sm:-mx-3");
        expect(mobileHinge?.className).toContain("w-[calc(100%+1rem)]");
        expect(mobileHinge?.className).toContain("sm:w-[calc(100%+1.5rem)]");

        const innerMobileBar = mobileHinge?.firstElementChild;
        expect(innerMobileBar).not.toBeNull();
        expect(innerMobileBar?.className).toContain("rounded-none");
        expect(innerMobileBar?.className).toContain("border-y-2");
        expect(innerMobileBar?.className).toContain("border-slate-950");
        await page.viewport(originalWidth, originalHeight);
    });

    it("should have one status readout in either layout, with the controls' READY default when a page sets no text", async () => {
        const originalWidth = window.innerWidth;
        const originalHeight = window.innerHeight;
        try {
            for (const [width, height] of [[1280, 800], [375, 667]]) {
                await page.viewport(width, height);
                const {container, unmount} = render(
                    <DarkModeProvider>
                        <div className="h-dvh">
                            <Pokedex>
                                <Pokedex.LeftScreen><div>Left</div></Pokedex.LeftScreen>
                                <Pokedex.LeftControls statusLabel="Mode"/>
                                <Pokedex.RightScreen><div>Right</div></Pokedex.RightScreen>
                            </Pokedex>
                        </div>
                    </DarkModeProvider>
                );

                const statuses = container.querySelectorAll("[role='status']");
                expect(statuses.length, `${width}x${height}`).toBe(1);
                expect(statuses[0].textContent).toBe("READY");
                unmount();
            }
        } finally {
            await page.viewport(originalWidth, originalHeight);
        }
    });
});
