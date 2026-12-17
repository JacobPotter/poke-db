import {FC} from "react";
import {capitalize} from "lodash";
import {ChevronLeftIcon, ChevronRightIcon} from "@heroicons/react/24/outline";
import {PokemonSpecies} from "@/models/pokemon.ts";

export interface FilterResultsProps {
    pokemon: PokemonSpecies[];
    /** Matches across all pages. */
    total: number;
    currentPage: number;
    totalPages: number;
    selectedId?: number;
    onSelect: (pokemonId: number) => void;
    onPreviousPage: () => void;
    onNextPage: () => void;
    onReset: () => void;
}

/**
 * FilterResults lists the Pokémon on the current page of a filtered search, so people
 * can see what matched and tap one, instead of being dropped on the first match.
 */
export const FilterResults: FC<FilterResultsProps> = ({
                                                          pokemon,
                                                          total,
                                                          currentPage,
                                                          totalPages,
                                                          selectedId,
                                                          onSelect,
                                                          onPreviousPage,
                                                          onNextPage,
                                                          onReset
                                                      }) => {
    if (total === 0 || pokemon.length === 0) {
        return (
            <section className="flex flex-col items-center justify-center gap-3 h-full flex-1 text-center p-4 font-mono">
                <p className="text-base font-bold text-slate-900 dark:text-white">No Pokémon match</p>
                <p className="text-sm text-sky-800 dark:text-sky-200">Try a shorter name or a different type.</p>
                <button
                    type="button"
                    onClick={onReset}
                    className="min-h-11 px-4 rounded-xl bg-amber-400 hover:bg-amber-300 text-slate-950 font-bold uppercase tracking-wider text-sm"
                >
                    Reset filter
                </button>
            </section>
        );
    }

    return (
        <section aria-label="Filter results" className="flex flex-col h-full w-full min-h-0 font-mono text-slate-900 dark:text-sky-50">
            <h1 className="text-base sm:text-lg font-bold text-slate-900 dark:text-white border-b border-sky-300 dark:border-sky-600/50 pb-1.5 mb-1.5 shrink-0">
                {total} {total === 1 ? "match" : "matches"}
            </h1>

            <ul className="flex flex-col gap-1 flex-grow min-h-0 overflow-y-auto">
                {pokemon.map(p => {
                    const variety = p.varieties?.[0];
                    const types = [variety?.primary_type?.name, variety?.secondary_type?.name].filter(Boolean).map(capitalize);
                    const isSelected = p.id === selectedId;
                    return (
                        <li key={p.id}>
                            <button
                                type="button"
                                onClick={() => onSelect(p.id)}
                                aria-current={isSelected ? "true" : undefined}
                                className={`w-full min-h-11 flex items-center gap-2 px-2 py-1 rounded-xl text-left transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-amber-300 ${
                                    isSelected
                                        ? "bg-sky-200 dark:bg-sky-600/80 ring-2 ring-amber-400"
                                        : "bg-sky-100 dark:bg-sky-900/60 hover:bg-sky-200 dark:hover:bg-sky-800/80"
                                }`}
                            >
                                {variety?.sprite_url ? (
                                    <img src={variety.sprite_url} alt="" aria-hidden="true"
                                         className="w-10 h-10 shrink-0 object-contain [image-rendering:pixelated]"/>
                                ) : (
                                    <span className="w-10 h-10 shrink-0" aria-hidden="true"/>
                                )}
                                <span className="text-sm text-sky-800 dark:text-sky-300 shrink-0">#{String(p.id).padStart(3, "0")}</span>
                                <span className="text-sm font-bold text-slate-900 dark:text-white truncate">{capitalize(p.name)}</span>
                                {types.length > 0 && (
                                    <span className="ml-auto text-xs text-sky-800 dark:text-sky-200 shrink-0">{types.join(" / ")}</span>
                                )}
                            </button>
                        </li>
                    );
                })}
            </ul>

            {totalPages > 1 && (
                <div className="flex items-center justify-between gap-2 pt-1.5 mt-1.5 border-t border-sky-300 dark:border-sky-600/40 shrink-0">
                    <button
                        type="button"
                        aria-label="Previous page"
                        onClick={onPreviousPage}
                        disabled={currentPage <= 1}
                        className="h-11 w-11 flex items-center justify-center rounded-xl bg-sky-100 dark:bg-sky-900/80 hover:bg-sky-200 dark:hover:bg-sky-800 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                        <ChevronLeftIcon className="w-5 h-5" aria-hidden="true"/>
                    </button>
                    <span className="text-sm text-sky-800 dark:text-sky-200">Page {currentPage} of {totalPages}</span>
                    <button
                        type="button"
                        aria-label="Next page"
                        onClick={onNextPage}
                        disabled={currentPage >= totalPages}
                        className="h-11 w-11 flex items-center justify-center rounded-xl bg-sky-100 dark:bg-sky-900/80 hover:bg-sky-200 dark:hover:bg-sky-800 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                        <ChevronRightIcon className="w-5 h-5" aria-hidden="true"/>
                    </button>
                </div>
            )}
        </section>
    );
};
