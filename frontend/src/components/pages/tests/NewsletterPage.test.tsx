import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {page, userEvent} from "@vitest/browser/context";
import {http, HttpResponse} from "msw";
import {render} from "@/test/utils";
import {worker} from "@/test/mocks/worker.ts";
import {NewsletterPage} from "@/components/pages/NewsletterPage.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";

function renderPage(urlParams?: Record<string, string>) {
    const screen = render(<DarkModeProvider><NewsletterPage/></DarkModeProvider>, {}, undefined, urlParams);
    // The Pokédex renders the layout for the viewport: at this size, the desktop grid.
    const desktop = () => screen.container.querySelector<HTMLElement>(".hidden.md\\:grid")!;
    const text = () => desktop().textContent ?? "";
    const subscribeWith = async (email: string) => {
        await userEvent.fill(desktop().querySelector<HTMLInputElement>("input[type=email]")!, email);
        await userEvent.click(desktop().querySelector<HTMLButtonElement>("button[type=submit]")!);
    };
    return {...screen, desktop, text, subscribeWith};
}

describe("NewsletterPage", () => {
    let originalWidth = 1280;
    let originalHeight = 800;

    beforeEach(async () => {
        originalWidth = window.innerWidth;
        originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
    });

    afterEach(async () => {
        await page.viewport(originalWidth, originalHeight);
    });

    it("gives the email field a light background and readable placeholder in light mode, and keeps it dark in dark mode", async () => {
        // DarkModeProvider applies the stored theme in an effect, so start in light mode
        localStorage.setItem("theme", "light");
        const screen = renderPage();
        await vi.waitFor(() => expect(document.documentElement.classList.contains("dark")).toBe(false));
        const input = screen.desktop().querySelector<HTMLInputElement>("input[type=email]")!;
        const rgb = (color: string) => color.match(/\d+(\.\d+)?/g)!.slice(0, 3).map(Number);
        const luminance = (color: string) => {
            const [r, g, b] = rgb(color).map((v) => {
                const c = v / 255;
                return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
            });
            return 0.2126 * r + 0.7152 * g + 0.0722 * b;
        };
        const contrast = (a: string, b: string) => {
            const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
            return (hi + 0.05) / (lo + 0.05);
        };
        const brightness = () => rgb(getComputedStyle(input).backgroundColor).reduce((a, b) => a + b) / 3;

        document.documentElement.classList.remove("dark");
        const background = getComputedStyle(input).backgroundColor;
        expect(brightness()).toBeGreaterThan(200);
        expect(contrast(getComputedStyle(input, "::placeholder").color, background)).toBeGreaterThanOrEqual(4.5);
        expect(contrast(getComputedStyle(input).color, background)).toBeGreaterThanOrEqual(4.5);

        document.documentElement.classList.add("dark");
        try {
            // The field has transition-all, so its colour animates into the dark value
            await vi.waitFor(() => expect(brightness()).toBeLessThan(70));
        } finally {
            document.documentElement.classList.remove("dark");
        }
    });

    it("subscribes and shows the server's confirmation message", async () => {
        const requests: unknown[] = [];
        worker.events.on("request:start", ({request}) => {
            if (request.url.endsWith("/newsletter/subscribe")) requests.push(request.url);
        });
        const screen = renderPage();
        expect(screen.desktop().querySelector("label")?.textContent).toBe("Email address");

        await screen.subscribeWith("ash@example.com");

        await vi.waitFor(() => expect(screen.text()).toContain("Check your inbox for a confirmation link."));
        expect(screen.text()).toContain("Almost there!");
        expect(requests).toHaveLength(1);
        worker.events.removeAllListeners();
    });

    it("trims the address before sending it", async () => {
        let sent = "";
        worker.use(http.post("/api/v1/newsletter/subscribe", async ({request}) => {
            sent = ((await request.json()) as { email: string }).email;
            return HttpResponse.json({message: "ok"}, {status: 202});
        }));
        const screen = renderPage();
        await screen.subscribeWith("  misty@example.com ");
        await vi.waitFor(() => expect(sent).toBe("misty@example.com"));
    });

    it("shows the API's error and keeps the form", async () => {
        const screen = renderPage();
        await screen.subscribeWith("bad@example.com");

        await vi.waitFor(() => expect(screen.desktop().querySelector("[role=alert]")?.textContent)
            .toContain("Enter one valid email address."));
        expect(screen.desktop().querySelector("input[type=email]")).toHaveAttribute("aria-invalid", "true");
    });

    it("shows a generic error when the API is unreachable", async () => {
        worker.use(http.post("/api/v1/newsletter/subscribe", () => HttpResponse.error()));
        const screen = renderPage();
        await screen.subscribeWith("ash@example.com");
        await vi.waitFor(() => expect(screen.desktop().querySelector("[role=alert]")?.textContent)
            .toContain("Something went wrong. Try again later."));
    });

    it("confirms a subscription from the email link, once", async () => {
        let calls = 0;
        worker.events.on("request:start", ({request}) => {
            if (request.url.endsWith("/newsletter/confirm")) calls++;
        });
        const screen = renderPage({confirm: "good"});
        await vi.waitFor(() => expect(screen.text()).toContain("You're subscribed! Look out for the next Pokémon of the Week."));
        expect(screen.text()).toContain("Subscribed!");
        expect(calls).toBe(1);
        worker.events.removeAllListeners();
    });

    it("explains an expired confirmation link", async () => {
        const screen = renderPage({confirm: "expired"});
        await vi.waitFor(() => expect(screen.text()).toContain("Couldn't confirm"));
        expect(screen.text()).toContain("This confirmation link expired.");
        expect(screen.desktop().querySelector("a[href='/newsletter']")?.textContent).toBe("Sign up again");
    });

    it("unsubscribes from the email link", async () => {
        const screen = renderPage({unsubscribe: "good"});
        await vi.waitFor(() => expect(screen.text()).toContain("won't get any more emails"));
        expect(screen.text()).toContain("Unsubscribed");
    });

    it("reports an invalid unsubscribe link", async () => {
        const screen = renderPage({unsubscribe: "nope"});
        await vi.waitFor(() => expect(screen.text()).toContain("This unsubscribe link is invalid."));
        expect(screen.text()).toContain("Couldn't unsubscribe");
    });
});
