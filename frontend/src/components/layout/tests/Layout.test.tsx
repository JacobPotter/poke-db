import {afterEach, describe, expect, it, vi} from "vitest";
import {render} from "vitest-browser-react";
import {DarkModeContext} from "@/context/DarkModeContext.tsx";
import Layout from "../Layout.tsx";
import {MemoryRouter, Route, Routes} from "react-router-dom";

describe("Layout", () => {
    afterEach(() => {
        vi.clearAllMocks();
    });

    it("should render the layout in light mode", () => {
        const darkModeContextValue = {
            dark: false, toggleDarkMode: () => {
            }
        };

        const TestComponent = () => (
            <DarkModeContext.Provider value={darkModeContextValue}>
                <MemoryRouter initialEntries={["/test"]}>
                    <Routes>
                        <Route path="/" element={<Layout/>}>
                            <Route path="test" element={<div data-testid="outlet">Mock Outlet</div>}/>
                        </Route>
                    </Routes>
                </MemoryRouter>
            </DarkModeContext.Provider>
        );

        const {container, getByTestId} = render(<TestComponent/>);

        // Check the layout is rendered correctly in light mode
        expect(container.firstChild).toHaveProperty("className", expect.not.stringContaining("dark"));

        // Check the presence of outlet within the layout
        expect(getByTestId("outlet")).not.toBeNull();
    });

    it("should render the layout in dark mode", () => {
        const darkModeContextValue = {
            dark: true, toggleDarkMode: () => {
            }
        };

        const TestComponent = () => (
            <DarkModeContext.Provider value={darkModeContextValue}>
                <MemoryRouter initialEntries={["/test"]}>
                    <Routes>
                        <Route path="/" element={<Layout/>}>
                            <Route path="test" element={<div data-testid="outlet">Mock Outlet</div>}/>
                        </Route>
                    </Routes>
                </MemoryRouter>
            </DarkModeContext.Provider>
        );

        const {container, getByTestId} = render(<TestComponent/>);

        expect(container.firstChild).toHaveProperty("className", expect.stringContaining("dark"));

        // Check the presence of outlet within the layout
        expect(getByTestId("outlet")).not.toBeNull();
    });

    it("should make the page exactly one viewport tall at every size, with no page scrolling", () => {
        const darkModeContextValue = {
            dark: false, toggleDarkMode: () => {
            }
        };

        const TestComponent = () => (
            <DarkModeContext.Provider value={darkModeContextValue}>
                <MemoryRouter initialEntries={["/test"]}>
                    <Routes>
                        <Route path="/" element={<Layout/>}>
                            <Route path="test" element={<div data-testid="outlet">Mock Outlet</div>}/>
                        </Route>
                    </Routes>
                </MemoryRouter>
            </DarkModeContext.Provider>
        );

        const {container} = render(<TestComponent/>);

        // One dynamic viewport tall at every size; only the Pokédex screens scroll inside
        const outerWrapper = container.firstChild as HTMLElement;
        const outerClasses = outerWrapper.className.split(" ");
        expect(outerClasses).toContain("w-full");
        expect(outerClasses).toContain("overflow-hidden");
        // 100vh for browsers without dvh, and dvh behind supports-[] where it exists: Tailwind emits .h-dvh before
        // .h-screen, so a plain h-screen h-dvh pair would always resolve to 100vh
        expect(outerClasses).toContain("h-screen");
        expect(outerClasses).toContain("supports-[height:100dvh]:h-dvh");
        expect(outerClasses).not.toContain("h-dvh");
        expect(getComputedStyle(outerWrapper).height).toBe(`${window.innerHeight}px`);
        expect(outerWrapper.className).not.toMatch(/min-h-|overflow-y-auto/);

        const contentContainer = outerWrapper.firstElementChild as HTMLElement;
        const contentClasses = contentContainer.className.split(" ");
        expect(contentClasses).toContain("h-full");
        // No 580px floor and no scrolling of its own, at any size
        expect(contentContainer.className).not.toMatch(/min-h-|overflow-y-auto/);

        const mainElement = container.querySelector("main");
        expect(mainElement).not.toBeNull();
        expect(mainElement?.className).toContain("w-full");
        expect(mainElement?.className).toContain("h-full");
        expect(mainElement?.className).toContain("flex-grow");
        expect(mainElement?.className).toContain("min-h-0");
        expect(mainElement?.className).toContain("md:max-h-full");
    });
});
