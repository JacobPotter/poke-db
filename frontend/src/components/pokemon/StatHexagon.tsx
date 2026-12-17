import {BaseStats} from "../../models/pokemon.ts";
import {CAP_HEIGHT, CENTER_X, CENTER_Y, hexPoint, LABEL_GAP, LINE_GAP, RADIUS, STAT_SCALE, VIEW_HEIGHT, VIEW_WIDTH} from "./statHexagonGeometry.ts";

export interface HexStat {
    key: keyof BaseStats;
    label: string;
    value: number;
}

interface StatHexagonProps {
    /** Six stats in game order, clockwise from the top: HP, Attack, Defense, Speed, Sp. Def, Sp. Atk. */
    stats: HexStat[];
    /** The value drawn at the outer edge. */
    scale?: number;
}

const toPoints = (radii: number[]) =>
    radii.map((r, i) => hexPoint(i, r).map(n => n.toFixed(2)).join(",")).join(" ");

const ring = (r: number) => toPoints(Array.from({length: 6}, () => r));

/** Where a corner's two label lines go, and which way they run from it. */
function labelPlacement(i: number): { x: number; y: number; anchor: "start" | "middle" | "end" } {
    const [x, y] = hexPoint(i, RADIUS);
    if (i === 0) return {x, y: y - LABEL_GAP - LINE_GAP, anchor: "middle"};
    if (i === 3) return {x, y: y + LABEL_GAP + CAP_HEIGHT, anchor: "middle"};
    // Side corners: centre the two lines on the corner's height.
    const nameY = y - LINE_GAP / 2 + CAP_HEIGHT / 2;
    return i < 3
        ? {x: x + LABEL_GAP, y: nameY, anchor: "start"}
        : {x: x - LABEL_GAP, y: nameY, anchor: "end"};
}

export const StatHexagon = ({stats, scale = STAT_SCALE}: StatHexagonProps) => {
    const radii = stats.map(s => RADIUS * Math.min(Math.max(s.value, 0), scale) / scale);
    const title = `Base stats: ${stats.map(s => `${s.label} ${s.value}`).join(", ")}`;

    return (
        <svg
            role="img"
            viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
            // Fill the panel's leftover height, but never below 12/14 of the viewBox, so text stays 12px+,
            // and no taller than 320px, so text stays under 20px on big screens.
            className="flex-1 basis-0 min-h-[199px] max-h-80 w-full"
            data-testid="stat-hexagon"
        >
            <title>{title}</title>

            {/* Grid: outer edge, faint rings at a third and two thirds, and the spokes */}
            <g fill="none">
                <polygon points={ring(RADIUS)} strokeWidth={1.5} strokeLinejoin="round" vectorEffect="non-scaling-stroke"
                         className="stroke-sky-400 dark:stroke-sky-500/70"/>
                <g strokeWidth={1} className="stroke-sky-200 dark:stroke-sky-700/50">
                    <polygon points={ring(RADIUS * 2 / 3)} vectorEffect="non-scaling-stroke"/>
                    <polygon points={ring(RADIUS / 3)} vectorEffect="non-scaling-stroke"/>
                </g>
                <g strokeWidth={1} className="stroke-sky-300 dark:stroke-sky-600/60">
                    {Array.from({length: 6}, (_, i) => {
                        const [x, y] = hexPoint(i, RADIUS);
                        return <line key={i} x1={CENTER_X} y1={CENTER_Y} x2={x} y2={y} vectorEffect="non-scaling-stroke"/>;
                    })}
                </g>
            </g>

            {stats.length === 6 && (
                <polygon
                    data-testid="stat-shape"
                    points={toPoints(radii)}
                    strokeWidth={2}
                    strokeLinejoin="round"
                    vectorEffect="non-scaling-stroke"
                    className="fill-sky-500/40 stroke-sky-700 dark:fill-sky-300/50 dark:stroke-sky-300"
                />
            )}

            {stats.map((stat, i) => {
                const {x, y, anchor} = labelPlacement(i);
                return (
                    <text key={stat.key} x={x} y={y} textAnchor={anchor} className="text-sm">
                        <tspan className="fill-amber-800 dark:fill-amber-300">{stat.label}</tspan>
                        <tspan x={x} dy={LINE_GAP} className="font-bold fill-slate-900 dark:fill-white">{stat.value}</tspan>
                    </text>
                );
            })}
        </svg>
    );
};
