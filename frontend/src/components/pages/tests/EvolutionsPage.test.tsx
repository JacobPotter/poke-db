import {afterEach, beforeEach, describe, expect, it} from "vitest";
import {page} from "@vitest/browser/context";
import {render} from "@/test/utils";
import {EvolutionsPage} from "@/components/pages/EvolutionsPage.tsx";
import {MovesPage} from "@/components/pages/MovesPage.tsx";

// Evolutions and Moves are placeholders: their tab row and Previous/Next have no actions yet.
describe.each([
    ["EvolutionsPage", EvolutionsPage],
    ["MovesPage", MovesPage],
])("%s", (_name, Page) => {
    let originalWidth = 1280;
    let originalHeight = 800;

    beforeEach(() => {
        originalWidth = window.innerWidth;
        originalHeight = window.innerHeight;
    });

    afterEach(async () => {
        await page.viewport(originalWidth, originalHeight);
    });

    it("should hide the dead tab row and Previous/Next on a phone", async () => {
        await page.viewport(375, 667);
        const {getByTestId, getByRole} = render(<div className="h-dvh"><Page/></div>);

        expect(getComputedStyle(getByTestId("tab-button-keypad-grid").element()).display).toBe("none");
        // Hidden, so they don't take height from the screens or reach the accessibility tree
        for (const name of ["Previous", "Next"]) {
            expect(getByRole("button", {name, includeHidden: true}).element()).not.toBeVisible();
            expect(getByRole("button", {name}).query()).toBeNull();
        }
    });

    it("should keep Previous/Next on desktop, disabled", async () => {
        await page.viewport(1280, 800);
        const {getByRole} = render(<div className="h-dvh"><Page/></div>);

        for (const name of ["Previous", "Next"]) {
            const button = getByRole("button", {name}).element() as HTMLButtonElement;
            expect(button).toBeVisible();
            expect(button.disabled).toBe(true);
        }
    });

    it("should keep the tab row on desktop", async () => {
        await page.viewport(1280, 800);
        const {getByTestId} = render(<div className="h-dvh"><Page/></div>);

        expect(getComputedStyle(getByTestId("tab-button-keypad-grid").element()).display).toBe("flex");
    });
});
