import {describe, expect, it} from "vitest";
import {PokemonDetails} from "../PokemonDetails.tsx";
import pokemon_page_1 from "@/test/fixtures/pokemon_page_1.json";
import {loader} from "@/loaders/pokemon.ts";
import Pokedex from "@/components/ui/pokedex/Pokedex.tsx";
import {PokemonSpecies} from "@/models/pokemon.ts";
import {render} from "@/test/utils";

describe("PokemonDetails", () => {
    it("should render base stats and traits for selected pokemon", () => {
        const mockSpecies = pokemon_page_1.pokemon[0] as PokemonSpecies;

        const {getByText} = render(
            <PokemonDetails/>,
            {wrapper: Pokedex.RightScreen},
            loader,
            {},
            {pokemonSpecies: mockSpecies}
        );

        expect(getByText("Bulbasaur")).toBeTruthy();
        expect(getByText("Base Stats")).toBeTruthy();
        expect(getByText("Weight: 6.9 kg")).toBeTruthy();
        expect(getByText("Height: 0.7 m")).toBeTruthy();
        expect(getByText("HP")).toBeTruthy();
        expect(getByText("Attack")).toBeTruthy();
        expect(getByText("Defense")).toBeTruthy();
        expect(getByText("Sp. Atk")).toBeTruthy();
        expect(getByText("Sp. Def")).toBeTruthy();
        expect(getByText("Speed")).toBeTruthy();
    });

    it("should show the real base stats from the API", async () => {
        const mockSpecies = pokemon_page_1.pokemon[0] as PokemonSpecies;

        const {getByText} = render(
            <PokemonDetails/>,
            {wrapper: Pokedex.RightScreen},
            loader,
            {},
            {pokemonSpecies: mockSpecies}
        );

        // Bulbasaur: 45 / 49 / 49 / 65 / 65 / 45, total 318.
        await expect.element(getByText("318", {exact: true})).toBeInTheDocument();
        expect(getByText("45", {exact: true}).elements()).toHaveLength(2);
        expect(getByText("49", {exact: true}).elements()).toHaveLength(2);
        expect(getByText("65", {exact: true}).elements()).toHaveLength(2);
    });

    it("should scale stat bars to 180 while labelling them out of 255", async () => {
        const species = pokemon_page_1.pokemon[0] as PokemonSpecies;
        const variety = species.varieties[0];
        const mockSpecies: PokemonSpecies = {
            ...species,
            varieties: [{...variety, base_stats: {...variety.base_stats!, attack: 200}}],
        };

        const {container, getByText} = render(
            <PokemonDetails pokemon={mockSpecies}/>,
            {wrapper: Pokedex.RightScreen},
            loader,
            {},
            {pokemonSpecies: mockSpecies}
        );

        await expect.element(getByText("200", {exact: true})).toBeInTheDocument();
        const bars = Array.from(container.querySelectorAll<HTMLElement>("div[style*='width']"));
        expect(bars).toHaveLength(6);
        // HP 45 of 180
        expect(bars[0].style.width).toBe("25%");
        // Attack 200 is past the 180 cap, so the bar is full
        expect(bars[1].style.width).toBe("100%");
        expect(getByText("/255", {exact: true}).elements()).toHaveLength(6);
    });

    it("should say stats are unavailable when the API has none", async () => {
        const species = pokemon_page_1.pokemon[0] as PokemonSpecies;
        const mockSpecies: PokemonSpecies = {
            ...species,
            varieties: [{...species.varieties[0], base_stats: undefined}],
        };

        const {getByText} = render(
            <PokemonDetails pokemon={mockSpecies}/>,
            {wrapper: Pokedex.RightScreen},
            loader,
            {},
            {pokemonSpecies: mockSpecies}
        );

        await expect.element(getByText("Stats unavailable")).toBeInTheDocument();
        expect(getByText("HP", {exact: true}).query()).toBeNull();
    });

    it("should display empty state when no pokemon is selected", () => {
        const {getByText} = render(
            <PokemonDetails pokemon={null}/>,
            {wrapper: Pokedex.RightScreen},
            loader,
            {},
            {pokemonSpecies: null}
        );

        expect(getByText("No Pokemon Selected")).toBeTruthy();
    });
});
