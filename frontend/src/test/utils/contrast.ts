// WCAG contrast for tests: colours come from getComputedStyle, and translucent layers are composited over what's
// behind them, so a ratio matches what the browser paints.

type RGBA = [number, number, number, number];

const parse = (color: string): RGBA => {
    const [r, g, b, a = 1] = color.match(/\d+(\.\d+)?/g)!.map(Number);
    return [r, g, b, a];
};

/** `top` painted over the opaque `bottom`. */
const over = ([r, g, b, a]: RGBA, [br, bg, bb]: RGBA): RGBA =>
    [r * a + br * (1 - a), g * a + bg * (1 - a), b * a + bb * (1 - a), 1];

/** The opaque colour behind an element's content: its background over its ancestors', down to white. */
export function effectiveBackground(el: Element): RGBA {
    const layers: RGBA[] = [];
    for (let node: Element | null = el; node; node = node.parentElement) {
        const layer = parse(getComputedStyle(node).backgroundColor);
        if (layer[3] > 0) layers.push(layer);
        if (layer[3] >= 1) break;
    }
    return layers.reduceRight<RGBA>((behind, layer) => over(layer, behind), [255, 255, 255, 1]);
}

const luminance = ([r, g, b]: RGBA) => {
    const [lr, lg, lb] = [r, g, b].map((v) => {
        const c = v / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * lr + 0.7152 * lg + 0.0722 * lb;
};

/** Contrast of a CSS colour (alpha allowed) painted over `el`'s effective background. */
export function contrastOn(color: string, el: Element): number {
    const background = effectiveBackground(el);
    const [hi, lo] = [luminance(over(parse(color), background)), luminance(background)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
}
