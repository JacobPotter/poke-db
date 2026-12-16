import {describe, expect, it} from "vitest";
import {render} from "vitest-browser-react";
import {createMemoryRouter, RouterProvider} from "react-router-dom";
import {PokedexNavButton} from "../PokedexNavButton.tsx";

function renderAt(path: string) {
    const router = createMemoryRouter([{path: "*", element: <PokedexNavButton/>}], {initialEntries: [path]});
    return render(<RouterProvider router={router}/>);
}

describe("PokedexNavButton", () => {
    it("links to the newsletter from the Pokédex", async () => {
        const {getByRole} = renderAt("/pokemon/stats");
        await expect.element(getByRole("link", {name: "Pokémon of the Week newsletter"}))
            .toHaveAttribute("href", "/newsletter");
    });

    it("links home from the newsletter page, including email links with a token", async () => {
        const {getByRole} = renderAt("/newsletter?confirm=abc");
        await expect.element(getByRole("link", {name: "Back to Pokédex"}))
            .toHaveAttribute("href", "/pokemon/stats");
    });

    it("falls back to the newsletter link outside a router", async () => {
        const {getByRole} = render(<PokedexNavButton/>);
        await expect.element(getByRole("link", {name: "Pokémon of the Week newsletter"}))
            .toHaveAttribute("href", "/newsletter");
    });
});
