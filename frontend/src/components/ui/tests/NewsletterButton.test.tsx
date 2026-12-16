import {describe, expect, it} from "vitest";
import {render as VBRRender} from "vitest-browser-react";
import {render} from "@/test/utils";
import {NewsletterButton} from "../NewsletterButton.tsx";

describe("NewsletterButton", () => {
    it("links to the newsletter page inside the router", async () => {
        const {getByRole} = render(<NewsletterButton/>);
        const link = getByRole("link", {name: "Pokémon of the Week newsletter"});
        await expect.element(link).toHaveAttribute("href", "/newsletter");
    });

    it("falls back to a plain link outside a router", async () => {
        const {getByRole} = VBRRender(<NewsletterButton/>);
        const link = getByRole("link", {name: "Pokémon of the Week newsletter"});
        await expect.element(link).toHaveAttribute("href", "/newsletter");
    });
});
