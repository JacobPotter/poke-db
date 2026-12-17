import {describe, expect, it, vi} from "vitest";
import {PokemonList} from "../PokemonList.tsx";
import {render} from "vitest-browser-react";
import pokemon_page_1 from '@/test/fixtures/pokemon_page_1.json';

describe("PokemonList", () => {
    it("renders a scrolling strip on mobile and a 6-column grid from md up", () => {
        const mockPokemonSelect = vi.fn();
        const items = pokemon_page_1.pokemon.slice(0, 6);
        const {getByRole, container} = render(
            <PokemonList
                pokemon={items}
                pokemonId={"3"}
                onPokemonSelect={mockPokemonSelect}
            />
        );

        const buttons = getByRole("button");
        expect(buttons.all()).toHaveLength(6);

        const list = container.querySelector("[data-testid='pokemon-list']");
        expect(list).toBeTruthy();
        expect(list?.className).toContain("overflow-x-auto");
        expect(list?.className).toContain("md:grid");
        expect(list?.className).toContain("md:grid-cols-6");
    });

    it("renders one thumbnail per pokemon at a tappable size", () => {
        const mockPokemonSelect = vi.fn();
        const items = pokemon_page_1.pokemon.slice(0, 3);
        const {getByRole, container} = render(
            <PokemonList
                pokemon={items}
                pokemonId={"1"}
                onPokemonSelect={mockPokemonSelect}
            />
        );

        const buttons = getByRole("button");
        expect(buttons.all()).toHaveLength(3);

        const thumbnail = container.querySelector("button");
        expect(thumbnail?.getBoundingClientRect().width).toBeGreaterThanOrEqual(44);
    });

    it("highlights the active pokemon item", () => {
        const mockPokemonSelect = vi.fn();
        const items = pokemon_page_1.pokemon.slice(0, 6);
        const {getByRole} = render(
            <PokemonList
                pokemon={items}
                pokemonId={"1"}
                onPokemonSelect={mockPokemonSelect}
            />
        );

        const activeItem = getByRole("button", {name: "Bulbasaur #001"});
        expect(activeItem.element().className).toContain("ring-amber-400");
        expect(activeItem.element().getAttribute("aria-current")).toBe("true");
    });
});
