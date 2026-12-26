import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {page} from "@vitest/browser/context";
import {render} from "@/test/utils";
import {NewsletterPage} from "@/components/pages/NewsletterPage.tsx";
import {AccountPage} from "@/components/pages/AccountPage.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";

const SIZES = [[320, 568], [375, 667], [667, 375], [768, 501], [1280, 800]] as const;

const FORMS: { name: string; label: string; params: Record<string, string>; Page: () => JSX.Element }[] = [
    {name: "sign-in", label: "Your account", params: {mode: "signin"}, Page: AccountPage},
    {name: "sign-up", label: "Your account", params: {mode: "register"}, Page: AccountPage},
    {name: "forgot password", label: "Your account", params: {mode: "forgot"}, Page: AccountPage},
    {name: "set password", label: "Your account", params: {password: "good"}, Page: AccountPage},
    {name: "newsletter", label: "Newsletter sign-up", params: {}, Page: NewsletterPage},
];

describe("Forms on small screens", () => {
    let original: [number, number] = [1280, 800];

    beforeEach(() => {
        original = [window.innerWidth, window.innerHeight];
    });

    afterEach(async () => {
        await page.viewport(...original);
    });

    // A centred form that is taller than its scroller would push its heading above the top, where it can't be reached
    it.each(FORMS)("keeps the whole $name form reachable by scrolling", async ({label, params, Page}) => {
        for (const [width, height] of SIZES) {
            await page.viewport(width, height);
            const screen = render(<DarkModeProvider><Page/></DarkModeProvider>, {}, undefined, params);
            const region = await vi.waitFor(() => {
                const el = screen.container.querySelector<HTMLElement>(`[role=region][aria-label='${label}']`)!;
                expect(el.querySelector("form h2")).not.toBeNull();
                return el;
            });
            region.scrollTop = 0;
            const heading = region.querySelector("form h2")!.getBoundingClientRect();
            expect(heading.top, `${width}x${height}`).toBeGreaterThanOrEqual(region.getBoundingClientRect().top);
            screen.unmount();
        }
    });
});
