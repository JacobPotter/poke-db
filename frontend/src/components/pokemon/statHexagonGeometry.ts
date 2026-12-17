// Pure geometry for StatHexagon, kept apart so the component file only exports components.

// The edge stands for 180, not 255: typical stats are 40–130 and almost none reach 255,
// so a 255 scale leaves every shape bunched in the middle. 180 and above touch the edge.
export const STAT_SCALE = 180;

// Everything below is in viewBox units. Labels are 14px (text-sm) in these units; the chart is
// sized to its panel, and on a phone draws at 12/14 of this size or more, so text stays at 12px+.
export const VIEW_WIDTH = 280;
export const RADIUS = 80;
/** Gap between a corner and its label. */
export const LABEL_GAP = 6;
/** Baseline-to-baseline distance from a stat's name to its value. */
export const LINE_GAP = 15;
/** About the cap height of 14px text: how far a name hangs below its baseline's top. */
export const CAP_HEIGHT = 10;
export const CENTER_X = VIEW_WIDTH / 2;
/** Room beyond the top and bottom corners for their two label lines, with the font's ascent and descent. */
const LABEL_SPACE = LABEL_GAP + CAP_HEIGHT + LINE_GAP + 5;
export const CENTER_Y = RADIUS + LABEL_SPACE;
export const VIEW_HEIGHT = 2 * (RADIUS + LABEL_SPACE);

/** Corner `i` of a hexagon of radius `r` around the chart's centre, clockwise from the top. */
export function hexPoint(i: number, r: number): [number, number] {
    const angle = (-90 + 60 * i) * Math.PI / 180;
    return [CENTER_X + r * Math.cos(angle), CENTER_Y + r * Math.sin(angle)];
}
