import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {TabButton, TabButtonContainer} from "../TabButton.tsx";
import {render} from "vitest-browser-react";
import {page} from "@vitest/browser/context";

describe("TabButton", () => {
    it("should render correctly and handle clicks", async () => {
        const handleClick = vi.fn();
        const {getByTestId, getByRole} = render(
            <TabButton type="info" label="Summary" onClick={handleClick} pulse/>
        );

        expect(getByTestId("info-icon")).not.toBeNull();
        const button = getByRole("button", {name: "Summary"});
        expect(button.element().className).toContain("ring-2");
        await button.click();
        expect(handleClick).toHaveBeenCalled();
    });

    it("should render keypad container housing on desktop and mobile", () => {
        const {getByRole, getByTestId} = render(
            <TabButtonContainer>
                <TabButton type="info" label="Summary"/>
                <TabButton type="details" label="Details"/>
                <TabButton type="other" label="Evolutions"/>
            </TabButtonContainer>
        );

        expect(getByTestId("tab-button-keypad-grid")).not.toBeNull();
        expect(getByTestId("tab-button-mobile-touch-bar")).not.toBeNull();
        expect(getByRole("button", {name: "Summary"})).not.toBeNull();
        expect(getByRole("button", {name: "Details"})).not.toBeNull();
        expect(getByRole("button", {name: "Evolutions"})).not.toBeNull();
    });

    describe("short labels and the thirds layout", () => {
        let originalWidth = 1280;
        let originalHeight = 800;

        beforeEach(() => {
            originalWidth = window.innerWidth;
            originalHeight = window.innerHeight;
        });

        afterEach(async () => {
            await page.viewport(originalWidth, originalHeight);
        });

        const renderTypesTabs = () => render(
            <TabButtonContainer layout="thirds">
                <TabButton type="info" label="Type Summary" shortLabel="Summary"/>
                <TabButton type="details" label="Type Matchups" shortLabel="Matchups"/>
                <TabButton type="other" label="Effectiveness Matrix" shortLabel="Matrix"/>
            </TabButtonContainer>
        );

        it("should show the short label below md, keeping the long one as the accessible name", async () => {
            await page.viewport(375, 667);
            const {getByRole, getByText} = renderTypesTabs();

            const button = getByRole("button", {name: "Type Matchups"}).element();
            expect(button.getAttribute("aria-label")).toBe("Type Matchups");
            expect(button.getAttribute("title")).toBe("Type Matchups");

            const shortLabel = getByText("Matchups").element();
            expect(button.contains(shortLabel)).toBe(true);
            expect(getComputedStyle(shortLabel).display).not.toBe("none");
            expect(shortLabel.getBoundingClientRect().width).toBeGreaterThan(0);
        });

        it("should hide the short label from md up", async () => {
            await page.viewport(1280, 800);
            const {getByRole, getByText} = renderTypesTabs();

            expect(getByRole("button", {name: "Type Matchups"})).not.toBeNull();
            expect(getComputedStyle(getByText("Matchups").element()).display).toBe("none");
        });

        it("should lay the bar out in three equal columns below md, and as a flex row from md up", async () => {
            await page.viewport(375, 667);
            const mobile = renderTypesTabs();
            const mobileBar = mobile.getByTestId("tab-button-mobile-touch-bar").element();
            expect(getComputedStyle(mobileBar).display).toBe("grid");
            const columns = getComputedStyle(mobileBar).gridTemplateColumns.split(" ").map(parseFloat);
            expect(columns).toHaveLength(3);
            expect(columns[1]).toBeCloseTo(columns[0], 0);
            expect(columns[2]).toBeCloseTo(columns[0], 0);
            mobile.unmount();

            await page.viewport(1280, 800);
            const desktop = renderTypesTabs();
            expect(getComputedStyle(desktop.getByTestId("tab-button-mobile-touch-bar").element()).display).toBe("flex");
        });

        it("should keep the default row layout a flex row below md", async () => {
            await page.viewport(375, 667);
            const {getByTestId} = render(
                <TabButtonContainer>
                    <TabButton type="info" label="Summary"/>
                </TabButtonContainer>
            );
            expect(getComputedStyle(getByTestId("tab-button-mobile-touch-bar").element()).display).toBe("flex");
        });
    });
});
