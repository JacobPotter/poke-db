import {describe, expect, it} from "vitest";
import {render} from "vitest-browser-react";
import {HexStat, StatHexagon} from "../StatHexagon.tsx";
import {CENTER_X, CENTER_Y, hexPoint, RADIUS, VIEW_HEIGHT, VIEW_WIDTH} from "../statHexagonGeometry.ts";

// Bulbasaur, in the hexagon's clockwise order.
const BULBASAUR: HexStat[] = [
    {key: "hp", label: "HP", value: 45},
    {key: "attack", label: "Attack", value: 49},
    {key: "defense", label: "Defense", value: 49},
    {key: "speed", label: "Speed", value: 45},
    {key: "special_defense", label: "Sp. Def", value: 65},
    {key: "special_attack", label: "Sp. Atk", value: 65},
];

/** The stat shape's points, in drawing order. */
function shapePoints(container: HTMLElement): [number, number][] {
    const shape = container.querySelector<SVGPolygonElement>("[data-testid='stat-shape']")!;
    expect(shape).not.toBeNull();
    return shape.getAttribute("points")!.trim().split(/\s+/)
        .map(pair => pair.split(",").map(Number) as [number, number]);
}

const distance = ([x, y]: [number, number]) => Math.hypot(x - CENTER_X, y - CENTER_Y);

describe("hexPoint", () => {
    it("puts corner 0 straight above the centre and walks clockwise in 60° steps", () => {
        const [x0, y0] = hexPoint(0, 100);
        expect(x0).toBeCloseTo(CENTER_X);
        expect(y0).toBeCloseTo(CENTER_Y - 100);

        // Corner 1 is up and to the right: 60° clockwise from the top.
        const [x1, y1] = hexPoint(1, 100);
        expect(x1).toBeCloseTo(CENTER_X + 100 * Math.sin(Math.PI / 3));
        expect(y1).toBeCloseTo(CENTER_Y - 50);

        // Corner 3 is straight below the centre.
        const [x3, y3] = hexPoint(3, 100);
        expect(x3).toBeCloseTo(CENTER_X);
        expect(y3).toBeCloseTo(CENTER_Y + 100);

        // Every corner sits at the radius it was given.
        for (const i of [0, 1, 2, 3, 4, 5]) {
            expect(distance(hexPoint(i, 42))).toBeCloseTo(42);
        }
        expect(hexPoint(4, 0)).toEqual([CENTER_X, CENTER_Y]);
    });
});

describe("StatHexagon", () => {
    it("labels the corners clockwise from the top: HP, Attack, Defense, Speed, Sp. Def, Sp. Atk", async () => {
        const {getByText} = render(<StatHexagon stats={BULBASAUR}/>);

        const box = (label: string) => getByText(label, {exact: true}).element().getBoundingClientRect();
        const hp = box("HP"), attack = box("Attack"), defense = box("Defense"),
            speed = box("Speed"), spDef = box("Sp. Def"), spAtk = box("Sp. Atk");
        const middle = (hp.left + hp.right) / 2;

        // HP is on top and Speed at the bottom.
        for (const other of [attack, defense, spDef, spAtk]) {
            expect(hp.top).toBeLessThan(other.top);
            expect(speed.top).toBeGreaterThan(other.top);
        }
        // Attack and Defense on the right, going down; Sp. Def and Sp. Atk on the left, going up.
        expect(attack.left).toBeGreaterThan(middle);
        expect(defense.left).toBeGreaterThan(middle);
        expect(attack.top).toBeLessThan(defense.top);
        expect(spDef.right).toBeLessThan(middle);
        expect(spAtk.right).toBeLessThan(middle);
        expect(spAtk.top).toBeLessThan(spDef.top);

        // Each value sits under its name.
        expect(getByText("65", {exact: true}).elements()).toHaveLength(2);
        const hpValue = getByText("45", {exact: true}).elements()[0].getBoundingClientRect();
        expect(hpValue.top).toBeGreaterThan(hp.top);
    });

    it("draws each stat at its share of 180 from the centre", () => {
        const {container} = render(<StatHexagon stats={BULBASAUR}/>);

        const points = shapePoints(container);
        expect(points).toHaveLength(6);
        // HP 45 of 180 is a quarter of the radius, straight up.
        expect(distance(points[0])).toBeCloseTo(RADIUS / 4, 1);
        expect(points[0][0]).toBeCloseTo(CENTER_X, 1);
        expect(points[0][1]).toBeLessThan(CENTER_Y);
    });

    it("clamps stats of 180 or more to the outer edge", () => {
        const stats = BULBASAUR.map(s => s.key === "defense" ? {...s, value: 200} : s);
        const {container, getByText} = render(<StatHexagon stats={stats}/>);

        const points = shapePoints(container);
        expect(distance(points[2])).toBeCloseTo(RADIUS, 1);
        // The label still shows the real value.
        expect(getByText("200", {exact: true}).elements()).toHaveLength(1);
    });

    it("keeps labels at 12px or more when squeezed into a small phone panel", () => {
        // About the panel a 320px-wide phone leaves for the chart, with almost no height to spare.
        const {container} = render(
            <div className="flex flex-col w-[246px] h-[100px]"><StatHexagon stats={BULBASAUR}/></div>
        );

        const svg = container.querySelector("svg")!;
        const box = svg.getBoundingClientRect();
        const scale = Math.min(box.width / VIEW_WIDTH, box.height / VIEW_HEIGHT);
        const fontSize = parseFloat(getComputedStyle(svg.querySelector("text")!).fontSize);
        expect(fontSize * scale).toBeGreaterThanOrEqual(12);
    });

    it("describes all six stats in its title, and shows no /255", () => {
        const {container} = render(<StatHexagon stats={BULBASAUR}/>);

        const svg = container.querySelector("svg")!;
        expect(svg.getAttribute("role")).toBe("img");
        expect(svg.querySelector("title")!.textContent)
            .toBe("Base stats: HP 45, Attack 49, Defense 49, Speed 45, Sp. Def 65, Sp. Atk 65");
        expect(container.textContent).not.toContain("/255");
        expect(container.textContent).not.toContain("255");
    });
});
