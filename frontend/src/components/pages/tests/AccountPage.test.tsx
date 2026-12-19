import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {page, userEvent} from "@vitest/browser/context";
import {http, HttpResponse} from "msw";
import {render} from "@/test/utils";
import {worker} from "@/test/mocks/worker.ts";
import {MOCK_ACCOUNT} from "@/test/mocks/handlers.ts";
import {AccountPage} from "@/components/pages/AccountPage.tsx";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";

function renderPage(urlParams?: Record<string, string>) {
    const screen = render(<DarkModeProvider><AccountPage/></DarkModeProvider>, {}, undefined, urlParams);
    // These tests run at a desktop size, where the Pokédex renders its desktop grid.
    const desktop = () => screen.container.querySelector<HTMLElement>(".hidden.md\\:grid")!;
    const text = () => desktop().textContent ?? "";
    const input = (name: string) => desktop().querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
    const button = (label: string) => [...desktop().querySelectorAll<HTMLButtonElement>("button")]
        .find((b) => b.textContent === label)!;
    return {...screen, desktop, text, input, button};
}

const signedIn = (newsletter = "none") =>
    worker.use(http.get("/api/v1/account", () => HttpResponse.json({...MOCK_ACCOUNT, newsletter})));

describe("AccountPage", () => {
    let originalWidth = 1280;
    let originalHeight = 800;

    beforeEach(async () => {
        originalWidth = window.innerWidth;
        originalHeight = window.innerHeight;
        await page.viewport(1280, 800);
    });

    afterEach(async () => {
        await page.viewport(originalWidth, originalHeight);
        worker.events.removeAllListeners();
    });

    it("signs in and shows the account", async () => {
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("Sign in"));
        await userEvent.fill(screen.input("email"), " ash@example.com ");
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.click(screen.button("Sign in"));

        await vi.waitFor(() => expect(screen.text()).toContain("Your account"));
        expect(screen.text()).toContain("ash@example.com");
        expect(screen.text()).toContain("You don't get Pokémon of the Week.");
    });

    it("shows a wrong password", async () => {
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
        await userEvent.fill(screen.input("email"), "ash@example.com");
        await userEvent.fill(screen.input("password"), "wrong-password");
        await userEvent.click(screen.button("Sign in"));
        await vi.waitFor(() => expect(screen.desktop().querySelector("[role=alert]")?.textContent)
            .toBe("Wrong email or password."));
    });

    it("emails a sign-up link", async () => {
        const screen = renderPage({mode: "register"});
        await vi.waitFor(() => expect(screen.text()).toContain("Create an account"));
        await userEvent.fill(screen.input("email"), "misty@example.com");
        await userEvent.click(screen.button("Email me a link"));
        await vi.waitFor(() => expect(screen.text()).toContain("Check your inbox for a link to choose your password."));
    });

    it("emails a reset link", async () => {
        const screen = renderPage({mode: "forgot"});
        await vi.waitFor(() => expect(screen.text()).toContain("Reset your password"));
        await userEvent.fill(screen.input("email"), "misty@example.com");
        await userEvent.click(screen.button("Email me a reset link"));
        await vi.waitFor(() => expect(screen.text()).toContain("we've emailed it a reset link"));
    });

    it("sets a password from an emailed link and signs in", async () => {
        let sent: unknown = null;
        worker.events.on("request:start", async ({request}) => {
            if (request.url.endsWith("/account/password")) sent = await request.clone().json();
        });
        const screen = renderPage({password: "good"});
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.fill(screen.input("confirm"), "pikachu-123");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your account"));
        expect(sent).toEqual({token: "good", password: "pikachu-123"});
    });

    it("catches passwords that don't match before sending them", async () => {
        const screen = renderPage({password: "good"});
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.fill(screen.input("confirm"), "pikachu-124");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(screen.text()).toContain("The passwords don't match."));
    });

    it("offers a new link when the emailed one expired", async () => {
        const screen = renderPage({password: "expired"});
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.fill(screen.input("confirm"), "pikachu-123");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(screen.text()).toContain("This link expired."));
        expect(screen.desktop().querySelector("a[href='/account?mode=forgot']")?.textContent)
            .toBe("Email me a new link");
    });

    it("subscribes the account to the newsletter", async () => {
        signedIn("pending");
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("haven't confirmed"));
        await userEvent.click(screen.button("Subscribe"));
        await vi.waitFor(() => expect(screen.text()).toContain("You get Pokémon of the Week every Monday."));
        expect(screen.button("Unsubscribe")).toBeTruthy();
    });

    it("signs out", async () => {
        signedIn();
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("Your account"));
        await userEvent.click(screen.button("Sign out"));
        await vi.waitFor(() => expect(screen.input("password")).toBeTruthy());
    });

    it("deletes the account after asking for the password", async () => {
        signedIn();
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("Your account"));
        await userEvent.click(screen.button("Delete account…"));
        await userEvent.fill(screen.input("delete-password"), "wrong-password");
        await userEvent.click(screen.button("Delete my account"));
        await vi.waitFor(() => expect(screen.text()).toContain("That password is wrong."));

        await userEvent.fill(screen.input("delete-password"), "pikachu-123");
        await userEvent.click(screen.button("Delete my account"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your account is deleted."));
    });

    it.each([{}, {mode: "register"}])("offers the configured providers (%o)", async (params) => {
        const screen = renderPage(params as Record<string, string>);
        const links = () => [...screen.desktop().querySelectorAll<HTMLAnchorElement>("a[href*='/oauth/']")];
        await vi.waitFor(() => expect(links().map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
            ["Continue with Google", "/api/v1/account/oauth/google/start"],
            ["Continue with GitHub", "/api/v1/account/oauth/github/start"],
        ]));
    });

    it("offers no providers when none are configured", async () => {
        worker.use(http.get("/api/v1/account/providers", () => HttpResponse.json({providers: []})));
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.button("Sign in")).toBeTruthy());
        expect(screen.text()).not.toContain("Continue with");
    });

    it.each([
        ["cancelled", "You cancelled the sign-in."],
        ["unverified", "That account has no verified email address."],
        ["anything-else", "We couldn't sign you in."],
    ])("explains a provider sign-in that failed (%s)", async (code, message) => {
        const screen = renderPage({oauthError: code});
        await vi.waitFor(() => expect(screen.desktop().querySelector("[role=alert]")?.textContent).toContain(message));
    });

    it("forgets a failed provider sign-in after signing in another way", async () => {
        const screen = renderPage({oauthError: "cancelled"});
        await vi.waitFor(() => expect(screen.text()).toContain("You cancelled the sign-in."));
        await userEvent.fill(screen.input("email"), "ash@example.com");
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.click(screen.button("Sign in"));
        await vi.waitFor(() => expect(screen.button("Sign out")).toBeTruthy());
        await userEvent.click(screen.button("Sign out"));
        await vi.waitFor(() => expect(screen.button("Sign in")).toBeTruthy());
        expect(screen.text()).not.toContain("You cancelled the sign-in.");
    });

    it("confirms deleting an account without a password by its address", async () => {
        worker.use(http.get("/api/v1/account", () =>
            HttpResponse.json({...MOCK_ACCOUNT, hasPassword: false, providers: ["github"]})));
        let sent: unknown = null;
        worker.events.on("request:start", async ({request}) => {
            if (request.method === "DELETE") sent = await request.clone().json();
        });
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("Signs in with GitHub"));
        await userEvent.click(screen.button("Delete account…"));
        await userEvent.fill(screen.input("delete-email"), "ash@example.com");
        await userEvent.click(screen.button("Delete my account"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your account is deleted."));
        expect(sent).toEqual({email: "ash@example.com"});
    });

    it("shows the sign-in form when the session ended in another tab", async () => {
        signedIn();
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.button("Subscribe")).toBeTruthy());
        worker.use(
            http.get("/api/v1/account", () => HttpResponse.json({message: "Sign in to see your account."}, {status: 401})),
            http.put("/api/v1/account/newsletter", () =>
                HttpResponse.json({message: "Sign in to see your account."}, {status: 401})),
        );
        await userEvent.click(screen.button("Subscribe"));
        await vi.waitFor(() => expect(screen.button("Sign in")).toBeTruthy());
    });

    it("offers a reset link to someone who is signed in", async () => {
        signedIn();
        const screen = renderPage({mode: "forgot"});
        await vi.waitFor(() => expect(screen.text()).toContain("Reset your password"));
    });

    it("goes back to the form to fix a mistyped address", async () => {
        const screen = renderPage({mode: "register"});
        await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
        await userEvent.fill(screen.input("email"), "ahs@example.com");
        await userEvent.click(screen.button("Email me a link"));
        await vi.waitFor(() => expect(screen.button("Use a different address")).toBeTruthy());
        await userEvent.click(screen.button("Use a different address"));
        expect(screen.input("email").value).toBe("ahs@example.com");
    });

    it("drops a typed delete password on sign-out, and leaves the deleted screen", async () => {
        signedIn();
        const screen = renderPage();
        const signInAgain = async () => {
            await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
            await userEvent.fill(screen.input("email"), "misty@example.com");
            await userEvent.fill(screen.input("password"), "pikachu-123");
            await userEvent.click(screen.button("Sign in"));
            await vi.waitFor(() => expect(screen.button("Delete account…")).toBeTruthy());
        };
        await vi.waitFor(() => expect(screen.button("Delete account…")).toBeTruthy());
        await userEvent.click(screen.button("Delete account…"));
        await userEvent.fill(screen.input("delete-password"), "ash-secret");
        await userEvent.click(screen.button("Sign out"));
        await signInAgain();
        await userEvent.click(screen.button("Delete account…"));
        expect(screen.input("delete-password").value).toBe("");
        await userEvent.fill(screen.input("delete-password"), "pikachu-123");
        await userEvent.click(screen.button("Delete my account"));
        await vi.waitFor(() => expect(screen.button("Back to sign in")).toBeTruthy());
        await userEvent.click(screen.button("Back to sign in"));
        await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
    });
});
