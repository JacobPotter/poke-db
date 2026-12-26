import {useQuery} from "@tanstack/react-query";
import {ProfilePokemon} from "@/models/account.ts";
import {PokemonSpecies} from "@/models/pokemon.ts";
import {getPokemonQueryOptions} from "@/query/keyFactories.ts";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {useDebounced} from "@/hooks/useDebounced.ts";
import {PokemonListItem} from "../pokemon/PokemonListItem.tsx";
import {Field, FormError, SECONDARY_BUTTON} from "./Field.tsx";

export interface PokemonPickerProps {
    /** What is being chosen, e.g. "avatar". */
    label: string;
    selected: ProfilePokemon | null;
    search: string;
    onSearchChange: (search: string) => void;
    onChoose: (pokemon: ProfilePokemon) => void;
    onCancel: () => void;
}

const toProfilePokemon = ({id, name, varieties}: PokemonSpecies): ProfilePokemon => ({
    id,
    name,
    spriteUrl: (varieties.find((v) => v.is_default) ?? varieties[0])?.sprite_url ?? "",
});

/** PokemonPicker searches the Pokédex by name and picks one species. */
export function PokemonPicker({label, selected, search, onSearchChange, onChoose, onCancel}: PokemonPickerProps) {
    const name = useDebounced(search.trim().toLowerCase());
    const {data, isPending, isError, error} = useQuery(getPokemonQueryOptions(1, name || undefined));
    const results = data?.pokemon ?? [];
    return (
        // Enter in the search box would otherwise submit the profile form around it.
        <div role="group" aria-label={`Choose your ${label}`}
             onKeyDown={(e) => {
                 if (e.key === "Enter" && e.target instanceof HTMLInputElement) e.preventDefault();
             }}
             className="flex flex-col gap-2 p-2 rounded-xl border border-sky-300 dark:border-sky-600/60">
            <Field label={`Find your ${label}`} type="search" name="pokemon-search" autoComplete="off" required={false}
                   value={search} onChange={onSearchChange} placeholder="pikachu"/>
            {isError && <FormError message={apiErrorMessage(error)}/>}
            {data && results.length === 0 && <p className="text-xs sm:text-sm">No Pokémon with that name.</p>}
            <div className="grid grid-cols-3 sm:grid-cols-6 gap-1.5 justify-items-center min-h-11" aria-busy={isPending}>
                {results.map((species) => (
                    <PokemonListItem key={species.id} pokemonSpecies={species} active={species.id === selected?.id}
                                     onPokemonSelect={() => onChoose(toProfilePokemon(species))}/>
                ))}
            </div>
            <button type="button" onClick={onCancel} className={SECONDARY_BUTTON}>Cancel</button>
        </div>
    );
}
