import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import React from "react";
import {render} from "@/test/utils";
import {TypesSummary} from "@/components/moveTypes/TypesSummary.tsx";
import {TypesChart} from "@/components/moveTypes/TypesChart.tsx";
import {MoveType} from "@/models/pokemon.ts";
import {contrastOn} from "@/test/utils/contrast.ts";
import {worker} from "@/test/mocks/worker.ts";
import {http, HttpResponse} from "msw";

// Badges paint their own background in both themes, so white text on them has to clear 4.5:1 in each.
const THEMES = ["light", "dark"] as const;

// Both components sit on a Pokédex screen: sky-200 in light mode, slate-900 in dark
const onScreen = (ui: React.ReactElement) => <div className="bg-sky-200 dark:bg-slate-900">{ui}</div>;

const flying: MoveType = {
    id: 3,
    name: "Flying",
    // The ids of the mock types below, so every group lists badges
    double_damage_to: [1],
    half_damage_to: [2],
    no_damage_to: [1],
    double_damage_from: [1, 2],
    half_damage_from: [2],
    img_url: "someImageUrl",
    no_damage_from: [1],
};

/** Every element whose text is white, with that text's contrast on what it's painted on. */
function whiteText(root: HTMLElement) {
    return Array.from(root.querySelectorAll<HTMLElement>("span, td, button, div"))
        .filter((el) => Array.from(el.childNodes).some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim()))
        .filter((el) => /^rgba?\(255, 255, 255/.test(getComputedStyle(el).color))
        .map((el) => ({text: el.textContent!.trim(), ratio: contrastOn(getComputedStyle(el).color, el)}));
}

describe("Type badges", () => {
    beforeEach(() => {
        // Water beats Fire and resists Water, so the matrix has 2x and ½ cells
        worker.use(http.get("/api/v1/type", () => HttpResponse.json({
            data: [
                {name: "fire", id: 1, double_damage_to: [], half_damage_to: [1, 2]},
                {name: "water", id: 2, double_damage_to: [1], half_damage_to: [2]},
            ],
            page: 1,
            pageSize: 2,
            total: 2,
        })));
    });

    afterEach(() => {
        document.documentElement.classList.remove("dark");
    });

    it.each(THEMES)("keep white text on Summary badges at 4.5:1 or more in %s mode", async (theme) => {
        document.documentElement.classList.toggle("dark", theme === "dark");
        const {container} = render(onScreen(<TypesSummary moveType={flying}/>));
        await vi.waitFor(() => {
            expect(container.textContent).toContain("Fire");
            expect(container.textContent).toContain("Water");
        });

        const badges = whiteText(container);
        expect(badges.map(({text}) => text)).toEqual(expect.arrayContaining(["Fire", "Water"]));
        for (const {text, ratio} of badges) {
            expect(ratio, `"${text}"`).toBeGreaterThanOrEqual(4.5);
        }
    });

    it.each(THEMES)("keep white text in the Matrix cells and legend at 4.5:1 or more in %s mode", async (theme) => {
        document.documentElement.classList.toggle("dark", theme === "dark");
        const {container} = render(onScreen(<TypesChart/>));
        await vi.waitFor(() => {
            const cells = Array.from(container.querySelectorAll("tbody td div")).map((c) => c.textContent);
            expect(cells).toContain("2x");
            expect(cells).toContain("½");
        });

        const cells = whiteText(container).filter(({text}) => /2x|½/.test(text));
        expect(cells.length).toBeGreaterThan(2);
        for (const {text, ratio} of cells) {
            expect(ratio, `"${text}"`).toBeGreaterThanOrEqual(4.5);
        }
    });
});
