import React, {useEffect, useRef} from "react";
import {PokemonSpecies} from "@/models/pokemon.ts";
import {PokemonListItem} from "./PokemonListItem.tsx";

export interface PokemonListProps {
    pokemon: PokemonSpecies[];
    pokemonId: string | undefined;
    onPokemonSelect: (pokemonId: number) => void;
    className?: string;
}

/**
 * PokemonList shows the current page as a horizontally scrolling thumbnail strip
 * below md, and as a six-column keypad grid from md up.
 */
export const PokemonList: React.FC<PokemonListProps> = ({pokemon, pokemonId, onPokemonSelect, className = ""}) => {
    const stripRef = useRef<HTMLDivElement>(null);

    // Keep the selected thumbnail in view when the strip scrolls sideways.
    useEffect(() => {
        const strip = stripRef.current;
        const active = strip?.querySelector<HTMLElement>('[aria-current="true"]');
        if (!strip || !active || strip.scrollWidth <= strip.clientWidth) return;
        strip.scrollTo?.({left: active.offsetLeft - (strip.clientWidth - active.offsetWidth) / 2, behavior: "smooth"});
    }, [pokemonId, pokemon]);

    // The strip hides its scrollbar like the chip row does: with a mouse attached, macOS Chromium draws a classic
    // 15px bar that would come out of the sprite's height. The arrows, swipes and auto-scroll still move it.
    return (
        <div
            ref={stripRef}
            data-testid="pokemon-list"
            className={`relative flex overflow-x-auto [scrollbar-width:none] snap-x snap-mandatory md:grid md:grid-cols-6 lg:grid-cols-6 md:overflow-visible gap-1.5 md:gap-1.5 p-0.5 short:p-0.5 sm:p-1 w-full h-full items-stretch content-center ${className}`}>
            {pokemon.map((p, index) => {
                const isActive = pokemonId ? p.id === parseInt(pokemonId, 10) : index === 0;
                return (
                    <PokemonListItem
                        onPokemonSelect={onPokemonSelect}
                        key={`${p.name}_${p.id}_list_item`}
                        active={isActive}
                        pokemonSpecies={p}
                    />
                );
            })}
        </div>
    );
};
