import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {PokemonList} from "../pokemon/PokemonList.tsx";
import {PokemonSummary} from "../pokemon/PokemonSummary.tsx";
import {PokemonDetails} from "../pokemon/PokemonDetails.tsx";
import {EvolutionChainSummary} from "../pokemon/EvolutionChainSummary.tsx";
import {FC, useCallback, useEffect, useRef, useState} from "react";
import {useLocation, useNavigate, useSearchParams} from "react-router-dom";
import {FilterForm} from "../pokemon/FilterForm.tsx";
import {FilterResults} from "../pokemon/FilterResults.tsx";
import {FilterChip} from "../pokemon/FilterChip.tsx";
import {useQueryClient} from "@tanstack/react-query";
import {usePokemon} from "@/query/hooks/usePokemon.ts";
import {getEvolutionChainQueryOptions} from "@/query/keyFactories.ts";
import {
    ChartBarIcon,
    ChevronLeftIcon,
    ChevronRightIcon,
    FunnelIcon,
    ShareIcon
} from "@heroicons/react/24/outline";

type TabName = "summary" | "stats" | "evolutions";
type RadioView = 'stats' | 'evolutions' | 'filter';

const RADIO_VIEWS: RadioView[] = ['stats', 'evolutions', 'filter'];

// Visible text next to each view icon: touch screens have no hover to explain an icon.
// Narrow desktops (md up to lg) give each tab well under 100px, so labels and icons step down there.
// Phone landscape (short) gives each tab a third of a half-width strip, so "Evolution" steps down there too.
const TAB_LABEL_CLASSES = "ml-1 xs:ml-1.5 md:ml-1 lg:ml-1.5 short:ml-1 text-xs xs:text-sm md:text-xs lg:text-sm short:text-xs font-mono font-bold tracking-tight xs:tracking-normal md:tracking-tight lg:tracking-normal short:tracking-tight drop-shadow-sm";
const TAB_ICON_SIZE = "w-4 h-4 xs:w-5 xs:h-5 md:w-4 md:h-4 lg:w-5 lg:h-5 short:w-4 short:h-4";

// The navigator's ‹ › arrows on phones: the desktop D-pad's left and right, one Pokémon at a time across pages.
const NAV_ARROW_CLASSES = "md:hidden shrink-0 w-11 h-11 rounded-lg bg-gradient-to-b from-slate-600 to-slate-800 border border-slate-500/80 text-slate-100 flex items-center justify-center focus:outline-none focus-visible:ring-2 focus-visible:ring-amber-400 disabled:opacity-40";

export const PokemonPage: FC = () => {
    const {pathname} = useLocation();
    const [searchParams] = useSearchParams();
    const queryClient = useQueryClient();

    const currentTab: TabName = (pathname.split("/")[2] as TabName) || 'stats';
    const navigate = useNavigate();

    const [editForm, setEditForm] = useState<boolean>(false);
    // After applying a filter the right screen lists the matches until one is picked.
    const [showResults, setShowResults] = useState<boolean>(false);

    const {
        pokemon,
        currentPokemon,
        currentPage,
        handleNext,
        handlePrevious,
        handlePreviousToLast,
        handlePokemonSelect,
        total,
        pageSize,
        refresh,
        resetFilters,
        isFetching: loading
    } = usePokemon();

    const totalPages = Math.max(1, Math.ceil((total ?? 1) / (pageSize ?? 1)));
    const hasActiveFilters = Boolean(searchParams.get("pokemonName") || searchParams.get("pokemonTypeId"));

    const activeVariety = currentPokemon?.varieties?.[0];

    const handlePrevPokemon = useCallback(() => {
        if (pokemon && pokemon.length > 0) {
            const currentIndex = pokemon.findIndex(p => p.id === currentPokemon?.id);
            if (currentIndex > 0) {
                handlePokemonSelect(pokemon[currentIndex - 1].id);
            } else if (currentPage > 1) {
                // Step back across the page boundary: the previous page's last Pokémon
                handlePreviousToLast();
            }
        }
    }, [pokemon, currentPokemon, currentPage, handlePokemonSelect, handlePreviousToLast]);

    const handleNextPokemon = useCallback(() => {
        if (pokemon && pokemon.length > 0) {
            const currentIndex = pokemon.findIndex(p => p.id === currentPokemon?.id);
            if (currentIndex >= 0 && currentIndex < pokemon.length - 1) {
                handlePokemonSelect(pokemon[currentIndex + 1].id);
            } else if (currentPage < totalPages) {
                handleNext();
            }
        }
    }, [pokemon, currentPokemon, currentPage, totalPages, handlePokemonSelect, handleNext]);

    // The navigator arrows stop at the very first and last Pokémon; anywhere else they roll over pages.
    const activeIndex = pokemon?.findIndex(p => p.id === currentPokemon?.id) ?? -1;
    // An empty list while a page loads isn't an end: disabling both arrows then would drop the pressed one's focus
    // to <body>, with no way to hand it back once the data arrives.
    const noList = !pokemon?.length && !loading;
    const isFirstPokemon = noList || (!!pokemon?.length && currentPage <= 1 && activeIndex <= 0);
    const isLastPokemon = noList || (!!pokemon?.length && currentPage >= totalPages && activeIndex >= pokemon.length - 1);

    // An arrow that reaches the end is disabled, which drops its focus to <body>. Hand focus to the other arrow
    // instead, so a keyboard user can keep going. The browser may already have blurred the disabled arrow by the
    // time this runs, so remember which arrow held focus last; any focus move to another element clears it.
    const prevArrowRef = useRef<HTMLButtonElement>(null);
    const nextArrowRef = useRef<HTMLButtonElement>(null);
    const focusedArrowRef = useRef<HTMLButtonElement | null>(null);
    useEffect(() => {
        const [ended, other] = isFirstPokemon ? [prevArrowRef.current, nextArrowRef.current]
            : isLastPokemon ? [nextArrowRef.current, prevArrowRef.current] : [null, null];
        const active = document.activeElement;
        if (ended && other && !other.disabled && focusedArrowRef.current === ended && (active === ended || active === document.body)) {
            other.focus();
        }
    }, [isFirstPokemon, isLastPokemon]);
    const trackArrowFocus = {
        onFocus: (e: React.FocusEvent<HTMLButtonElement>) => {
            focusedArrowRef.current = e.currentTarget;
        },
        onBlur: (e: React.FocusEvent<HTMLButtonElement>) => {
            if (e.relatedTarget) focusedArrowRef.current = null;
        },
    };

    const handleTabChange = useCallback((tabName: string) => {
        navigate({pathname: `/pokemon/${tabName}`, search: `?${searchParams.toString()}`});
    }, [navigate, searchParams]);

    const handleSelectStats = useCallback(() => {
        setEditForm(false);
        setShowResults(false);
        if (currentTab !== "stats") {
            handleTabChange("stats");
        }
    }, [currentTab, handleTabChange]);

    const handleSelectEvolutions = useCallback(() => {
        setEditForm(false);
        setShowResults(false);
        if (currentTab !== "evolutions") {
            handleTabChange("evolutions");
        }
    }, [currentTab, handleTabChange]);

    const handleSelectFilter = useCallback(() => {
        setEditForm(true);
    }, []);

    const handleRadioKeyDown = useCallback((e: React.KeyboardEvent<HTMLButtonElement>, view: RadioView) => {
        let step = 0;
        if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
            step = 1;
        } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
            step = -1;
        } else {
            return;
        }
        e.preventDefault();

        const nextView = RADIO_VIEWS[(RADIO_VIEWS.indexOf(view) + step + RADIO_VIEWS.length) % RADIO_VIEWS.length];
        if (nextView === 'stats') {
            handleSelectStats();
        } else if (nextView === 'evolutions') {
            handleSelectEvolutions();
        } else {
            setEditForm(true);
        }

        // Roving tabindex: move focus to the radio that is now checked
        e.currentTarget.closest('[role="radiogroup"]')
            ?.querySelectorAll<HTMLButtonElement>('[role="radio"]')[RADIO_VIEWS.indexOf(nextView)]
            ?.focus();
    }, [handleSelectStats, handleSelectEvolutions]);

    const handleResultSelect = useCallback((pokemonId: number) => {
        handlePokemonSelect(pokemonId);
        setShowResults(false);
    }, [handlePokemonSelect]);

    const handleClearFilter = useCallback(() => {
        resetFilters();
        setEditForm(false);
        setShowResults(false);
    }, [resetFilters]);

    const showingResults = showResults && hasActiveFilters && !editForm;
    const isFilterSelected = editForm || showingResults;
    const isStatsSelected = currentTab === "stats" && !isFilterSelected;
    const isEvolutionsSelected = currentTab === "evolutions" && !isFilterSelected;

    useEffect(() => {
        if (currentPokemon?.id) {
            queryClient.prefetchQuery(getEvolutionChainQueryOptions(currentPokemon.id));
        }
    }, [currentPokemon, queryClient]);

    return (
        <Pokedex onRefresh={refresh} refreshLabel="Refresh Pokemon Data">
            <Pokedex.LeftScreen label="Pokémon summary" loading={loading} onSwipeLeft={handleNextPokemon} onSwipeRight={handlePrevPokemon}>
                <PokemonSummary pokemonSpecies={currentPokemon}/>
            </Pokedex.LeftScreen>

            <Pokedex.LeftControls
                dpad={{
                    onLeft: handlePrevPokemon,
                    onRight: handleNextPokemon,
                    onUp: handlePrevious,
                    onDown: handleNext,
                    disabled: loading
                }}
                statusText={currentPokemon?.id ? `#${String(currentPokemon.id).padStart(3, '0')} ${currentPokemon.name?.toUpperCase()}` : "READY"}
                statusLabel="Active Pokemon"
                onBlackButtonClick={() => {
                    const audio = document.querySelector('audio');
                    if (audio && audio.src) {
                        audio.currentTime = 0;
                        audio.play().catch(() => {
                        });
                    } else if (activeVariety?.cry) {
                        const tempAudio = new Audio(activeVariety.cry);
                        tempAudio.play().catch(() => {
                        });
                    } else {
                        refresh();
                    }
                }}
                blackButtonLabel="Play Cry"
            />

            <Pokedex.RightScreen label="Pokémon details" size={'large'} loading={loading}>
                {!editForm && <FilterChip total={total} onClear={handleClearFilter}/>}
                {editForm ? (
                    <FilterForm
                        onSubmit={() => {
                            setEditForm(false);
                            setShowResults(false);
                        }}
                        onApply={() => {
                            setEditForm(false);
                            setShowResults(true);
                        }}
                    />
                ) : showingResults ? (
                    <FilterResults
                        pokemon={pokemon ?? []}
                        total={total ?? 0}
                        currentPage={currentPage}
                        totalPages={totalPages}
                        selectedId={currentPokemon?.id}
                        onSelect={handleResultSelect}
                        onPreviousPage={handlePrevious}
                        onNextPage={handleNext}
                        onReset={handleClearFilter}
                    />
                ) : currentTab === 'evolutions' ? (
                    <EvolutionChainSummary
                        pokemonSpecies={currentPokemon}
                        onPokemonSelect={handlePokemonSelect}
                    />
                ) : (
                    <PokemonDetails pokemon={currentPokemon}/>
                )}
            </Pokedex.RightScreen>

            <Pokedex.TabButtons>
                <button
                    ref={prevArrowRef}
                    type="button"
                    aria-label="Previous Pokémon"
                    title="Previous Pokémon"
                    onClick={handlePrevPokemon}
                    disabled={isFirstPokemon}
                    className={NAV_ARROW_CLASSES}
                    {...trackArrowFocus}
                >
                    <ChevronLeftIcon aria-hidden="true" className="w-6 h-6"/>
                </button>
                <PokemonList
                    onPokemonSelect={handlePokemonSelect}
                    pokemon={pokemon ?? []}
                    pokemonId={currentPokemon && currentPokemon.id ? currentPokemon.id.toString() : "1"}
                    className="min-w-0 flex-1"
                />
                <button
                    ref={nextArrowRef}
                    type="button"
                    aria-label="Next Pokémon"
                    title="Next Pokémon"
                    onClick={handleNextPokemon}
                    disabled={isLastPokemon}
                    className={NAV_ARROW_CLASSES}
                    {...trackArrowFocus}
                >
                    <ChevronRightIcon aria-hidden="true" className="w-6 h-6"/>
                </button>
            </Pokedex.TabButtons>

            <Pokedex.KeyboardButtons>
                <div className="flex items-center justify-between gap-2 sm:gap-3 md:gap-4 w-full">
                    {/* Left Dual Pill Vents: decorative, so they make way for the tabs on narrow desktops (md up to xl) */}
                    <Pokedex.DualPillVents className="hidden sm:flex md:hidden xl:flex short:hidden flex-shrink-0"/>

                    <div
                        role="radiogroup"
                        aria-label="Right screen view selection"
                        className="grid grid-cols-3 gap-1.5 sm:gap-2 md:gap-2.5 flex-1 w-full items-center"
                    >
                        {/* Base Stats View Pill */}
                        <Pokedex.PillButton
                            color="red"
                            size="large"
                            role="radio"
                            selected={isStatsSelected}
                            tabIndex={isStatsSelected ? 0 : -1}
                            onClick={handleSelectStats}
                            onKeyDown={(e) => handleRadioKeyDown(e, 'stats')}
                            ariaLabel="View Base Stats"
                            title="View Base Stats"
                        >
                            <ChartBarIcon aria-hidden="true"
                                          className={`${TAB_ICON_SIZE} shrink-0 text-white drop-shadow-sm`}/>
                            <span className={TAB_LABEL_CLASSES}>Stats</span>
                        </Pokedex.PillButton>

                        {/* Evolution Chain View Pill */}
                        <Pokedex.PillButton
                            color="cyan"
                            size="large"
                            role="radio"
                            selected={isEvolutionsSelected}
                            tabIndex={isEvolutionsSelected ? 0 : -1}
                            onClick={handleSelectEvolutions}
                            onKeyDown={(e) => handleRadioKeyDown(e, 'evolutions')}
                            ariaLabel="View Evolution Chain"
                            title="View Evolution Chain"
                        >
                            <ShareIcon aria-hidden="true"
                                       className={`${TAB_ICON_SIZE} shrink-0 text-white drop-shadow-sm`}/>
                            <span className={TAB_LABEL_CLASSES}>Evolution</span>
                        </Pokedex.PillButton>

                        {/* Filter Pill Button */}
                        <Pokedex.PillButton
                            color={hasActiveFilters || isFilterSelected ? "amber" : "slate"}
                            size="large"
                            role="radio"
                            selected={isFilterSelected}
                            tabIndex={isFilterSelected ? 0 : -1}
                            onClick={handleSelectFilter}
                            onKeyDown={(e) => handleRadioKeyDown(e, 'filter')}
                            ariaLabel="Filter"
                            title="Filter Pokemon"
                            className="relative"
                        >
                            <FunnelIcon aria-hidden="true"
                                        className={`${TAB_ICON_SIZE} shrink-0 ${hasActiveFilters || isFilterSelected ? 'text-amber-950' : 'text-white'} drop-shadow-sm`}/>
                            <span className={`${TAB_LABEL_CLASSES} ${hasActiveFilters || isFilterSelected ? 'text-amber-950' : ''}`}>Filter</span>
                            {hasActiveFilters && !isFilterSelected && (
                                <span
                                    className="absolute -top-1 -right-1 w-2.5 h-2.5 rounded-full bg-red-500 ring-2 ring-slate-900 animate-pulse"/>
                            )}
                        </Pokedex.PillButton>
                    </div>

                    {/* Right Dual Pill Vents */}
                    <Pokedex.DualPillVents className="hidden sm:flex md:hidden xl:flex short:hidden flex-shrink-0"/>
                </div>
            </Pokedex.KeyboardButtons>
        </Pokedex>
    );
};
