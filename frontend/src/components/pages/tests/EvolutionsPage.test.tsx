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

    it("should hide the dead tab row on a phone and mark Previous/Next as disabled", async () => {
        await page.viewport(375, 667);
        const {getByTestId, getByRole} = render(<div className="h-dvh"><Page/></div>);

        expect(getComputedStyle(getByTestId("tab-button-keypad-grid").element()).display).toBe("none");
        expect((getByRole("button", {name: "Previous"}).element() as HTMLButtonElement).disabled).toBe(true);
        expect((getByRole("button", {name: "Next"}).element() as HTMLButtonElement).disabled).toBe(true);
    });

    it("should keep the tab row on desktop", async () => {
        await page.viewport(1280, 800);
        const {getByTestId} = render(<div className="h-dvh"><Page/></div>);

        expect(getComputedStyle(getByTestId("tab-button-keypad-grid").element()).display).toBe("flex");
    });
});
