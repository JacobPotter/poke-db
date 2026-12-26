import {StrictMode} from "react";
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import {page, userEvent} from "@vitest/browser/context";
import {http, HttpResponse} from "msw";
import {render} from "@/test/utils";
import {worker} from "@/test/mocks/worker.ts";
import {MOCK_ACCOUNT} from "@/test/mocks/handlers.ts";
import {AccountPage} from "@/components/pages/AccountPage.tsx";
import {signedInHint} from "@/query/signedInHint.ts";
import {Account} from "@/models/account.ts";
import {DarkModeProvider} from "@/context/DarkModeContext.tsx";

function renderPage(urlParams?: Record<string, string>) {
    const screen = render(<StrictMode><DarkModeProvider><AccountPage/></DarkModeProvider></StrictMode>, {}, undefined, urlParams);
    // These tests run at a desktop size, where the Pokédex renders its desktop grid.
    const desktop = () => screen.container.querySelector<HTMLElement>(".hidden.md\\:grid")!;
    const text = () => desktop().textContent ?? "";
    const input = (name: string) => desktop().querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
    const button = (label: string) => [...desktop().querySelectorAll<HTMLButtonElement>("button")]
        .find((b) => b.textContent === label)!;
    const labelled = (label: string) => desktop().querySelector<HTMLElement>(`[aria-label="${label}"]`)!;
    return {...screen, desktop, text, input, button, labelled};
}

const signedIn = (account: Partial<Account> = {}) =>
    worker.use(http.get("/api/v1/account", () => HttpResponse.json({...MOCK_ACCOUNT, ...account})));

/** Records the JSON body of the next request to a path. */
function capture(method: string, path: string) {
    const sent: { body: unknown } = {body: null};
    worker.events.on("request:start", async ({request}) => {
        if (request.method === method && request.url.endsWith(path)) sent.body = await request.clone().json();
    });
    return sent;
}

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
        signedInHint.set(false);
    });

    it("signs in and shows the account", async () => {
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.text()).toContain("Sign in"));
        await userEvent.fill(screen.input("email"), " ash@example.com ");
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.click(screen.button("Sign in"));

        await vi.waitFor(() => expect(screen.text()).toContain("Your account"));
        expect(screen.text()).toContain("ash@example.com");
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
        signedIn({newsletter: "pending"});
        const screen = renderPage({tab: "settings"});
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
        const screen = renderPage({tab: "data"});
        await vi.waitFor(() => expect(screen.text()).toContain("Your data"));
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
        ["anything-else", "That didn't work."],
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
        signedIn({hasPassword: false, providers: ["github"]});
        const sent = capture("DELETE", "/account");
        const screen = renderPage({tab: "data"});
        await vi.waitFor(() => expect(screen.button("Delete account…")).toBeTruthy());
        await userEvent.click(screen.button("Delete account…"));
        await userEvent.fill(screen.input("delete-email"), "ash@example.com");
        await userEvent.click(screen.button("Delete my account"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your account is deleted."));
        expect(sent.body).toEqual({email: "ash@example.com"});
    });

    it("saves a display name and an avatar found by name", async () => {
        signedIn();
        const sent = capture("PUT", "/account/profile");
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.input("display-name")).toBeTruthy());
        expect(screen.button("Save profile").disabled).toBe(true);
        await userEvent.fill(screen.input("display-name"), "Ash");
        await userEvent.click(screen.labelled("Choose your avatar"));
        await userEvent.fill(screen.input("pokemon-search"), "Ivy");
        await vi.waitFor(() => {
            expect(screen.labelled("Ivysaur #002")).toBeTruthy();
            expect(screen.labelled("Bulbasaur #001")).toBeNull();
        });
        await userEvent.click(screen.labelled("Ivysaur #002"));
        expect(screen.input("pokemon-search"), "choosing closes the picker").toBeNull();
        await userEvent.click(screen.button("Save profile"));
        await vi.waitFor(() => expect(screen.text()).toContain("Profile saved."));
        expect(sent.body).toEqual({displayName: "Ash", avatarSpeciesId: 2, favoriteSpeciesId: null});
    });

    it("keeps edits when switching tabs, and drops them on sign-out", async () => {
        signedIn();
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.input("display-name")).toBeTruthy());
        await userEvent.fill(screen.input("display-name"), "Ash");
        await userEvent.click(screen.labelled("Settings"));
        await vi.waitFor(() => expect(screen.text()).toContain("Change password"));
        await userEvent.click(screen.labelled("Profile"));
        await vi.waitFor(() => expect(screen.input("display-name")?.value).toBe("Ash"));
        await userEvent.click(screen.button("Sign out"));
        await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
        await userEvent.fill(screen.input("email"), "misty@example.com");
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.click(screen.button("Sign in"));
        await vi.waitFor(() => expect(screen.input("display-name")?.value).toBe(""));
    });

    it("changes the password", async () => {
        signedIn();
        const screen = renderPage({tab: "settings"});
        await vi.waitFor(() => expect(screen.input("current-password")).toBeTruthy());
        await userEvent.fill(screen.input("current-password"), "wrong-password");
        await userEvent.fill(screen.input("new-password"), "raichu-456");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(screen.text()).toContain("That password is wrong."));
        await userEvent.fill(screen.input("current-password"), "pikachu-123");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your other browsers are signed out."));
        expect(screen.input("new-password").value).toBe("");
    });

    it("sets a first password without asking for a current one", async () => {
        signedIn({hasPassword: false, providers: ["google"]});
        const sent = capture("PUT", "/account/password");
        const screen = renderPage({tab: "settings"});
        await vi.waitFor(() => expect(screen.text()).toContain("Set a password"));
        expect(screen.input("current-password")).toBeNull();
        await userEvent.fill(screen.input("new-password"), "pikachu-123");
        await userEvent.click(screen.button("Save password"));
        await vi.waitFor(() => expect(sent.body).toEqual({newPassword: "pikachu-123"}));
    });

    it("emails a link to a new address", async () => {
        signedIn();
        const screen = renderPage({tab: "settings"});
        await vi.waitFor(() => expect(screen.input("new-email")).toBeTruthy());
        await userEvent.fill(screen.input("new-email"), "new@example.com");
        await userEvent.fill(screen.input("email-password"), "pikachu-123");
        await userEvent.click(screen.button("Email me a link"));
        await vi.waitFor(() => expect(screen.text()).toContain("Open the link we emailed to new@example.com"));
    });

    it.each([
        ["good", "Your account now uses this email address."],
        ["taken", "Another account already uses that address."],
    ])("handles a new-address link (%s), sending it once", async (token, message) => {
        let requests = 0;
        worker.events.on("request:start", ({request}) => {
            if (request.url.endsWith("/email/confirm")) requests++;
        });
        signedIn();
        const screen = renderPage({email: token});
        await vi.waitFor(() => expect(screen.text()).toContain(message));
        expect(requests).toBe(1);
        expect(screen.desktop().querySelector("a[href='/account']")).toBeTruthy();
    });

    it("links and unlinks providers", async () => {
        signedIn({providers: ["google"]});
        const screen = renderPage({tab: "settings", oauthError: "taken"});
        await vi.waitFor(() => expect(screen.labelled("Link GitHub")).toBeTruthy());
        expect(screen.text()).toContain("That login already belongs to another PokeDB account.");
        const sent = capture("POST", "/account/identities/github");
        await userEvent.fill(screen.input("link-password"), "wrong-password");
        await userEvent.click(screen.labelled("Link GitHub"));
        await vi.waitFor(() => expect(screen.text()).toContain("That password is wrong."));
        expect(sent.body).toEqual({password: "wrong-password"});
        await userEvent.click(screen.labelled("Unlink Google"));
        await vi.waitFor(() => expect(screen.labelled("Link Google")).toBeTruthy());
    });

    it("asks to sign in before confirming a new address", async () => {
        const screen = renderPage({email: "good"});
        await vi.waitFor(() => expect(screen.text()).toContain("Sign in to finish changing your address."));
        await userEvent.fill(screen.input("email"), "ash@example.com");
        await userEvent.fill(screen.input("password"), "pikachu-123");
        await userEvent.click(screen.button("Sign in"));
        await vi.waitFor(() => expect(screen.text()).toContain("Your account now uses this email address."));
    });

    it("cancels a pending change of address", async () => {
        signedIn({pendingEmail: "new@example.com"});
        const screen = renderPage({tab: "settings"});
        await vi.waitFor(() => expect(screen.button("Cancel the change")).toBeTruthy());
        await userEvent.click(screen.button("Cancel the change"));
        await vi.waitFor(() => expect(screen.text()).not.toContain("Open the link we emailed"));
    });

    it("doesn't save the profile on Enter in the Pokémon search", async () => {
        signedIn();
        const sent = capture("PUT", "/account/profile");
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.input("display-name")).toBeTruthy());
        await userEvent.fill(screen.input("display-name"), "Ash");
        await userEvent.click(screen.labelled("Choose your avatar"));
        await userEvent.type(screen.input("pokemon-search"), "ivy{Enter}");
        await new Promise((resolve) => setTimeout(resolve, 100));
        expect(sent.body).toBeNull();
    });

    it("names its tabs on desktop too", async () => {
        signedIn();
        const screen = renderPage();
        await vi.waitFor(() => expect(screen.labelled("Settings")).toBeTruthy());
        const name = [...screen.labelled("Settings").querySelectorAll("span")].find((s) => s.textContent === "Settings")!;
        expect(name.getBoundingClientRect().width).toBeGreaterThan(0);
    });

    it("offers the data as a download", async () => {
        signedIn();
        const screen = renderPage({tab: "data"});
        await vi.waitFor(() => expect(screen.desktop().querySelector("a[download]")?.getAttribute("href"))
            .toBe("/api/v1/account/export"));
    });

    it("shows the sign-in form when the session ended in another tab", async () => {
        signedIn();
        const screen = renderPage({tab: "settings"});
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
        const screen = renderPage({tab: "data"});
        const signInAgain = async () => {
            await vi.waitFor(() => expect(screen.input("email")).toBeTruthy());
            await userEvent.fill(screen.input("email"), "misty@example.com");
            await userEvent.fill(screen.input("password"), "pikachu-123");
            await userEvent.click(screen.button("Sign in"));
            await vi.waitFor(() => expect(screen.input("display-name")).toBeTruthy());
            await userEvent.click(screen.labelled("Your data"));
            await vi.waitFor(() => expect(screen.button("Delete account…")).toBeTruthy());
        };
        await vi.waitFor(() => expect(screen.button("Delete account…")).toBeTruthy());
        await userEvent.click(screen.button("Delete account…"));
        await userEvent.fill(screen.input("delete-password"), "ash-secret");
        await userEvent.click(screen.labelled("Profile"));
        await vi.waitFor(() => expect(screen.button("Sign out")).toBeTruthy());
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
