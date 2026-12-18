import {PokemonSpecies, PokemonVariety} from "../../models/pokemon.ts";
import {useOutletContext} from "react-router-dom";
import {capitalize} from "lodash";
import {useMemo} from "react";
import {HexStat, StatHexagon} from "./StatHexagon.tsx";

interface PokemonDetailsProps {
    pokemon?: PokemonSpecies | null;
}

/** In the hexagon's corner order: clockwise from the top, as on the games' stat screen. */
const STAT_CONFIG: Omit<HexStat, "value">[] = [
    {key: "hp", label: "HP"},
    {key: "attack", label: "Attack"},
    {key: "defense", label: "Defense"},
    {key: "speed", label: "Speed"},
    {key: "special_defense", label: "Sp. Def"},
    {key: "special_attack", label: "Sp. Atk"},
];

export const PokemonDetails = ({pokemon: propPokemon}: PokemonDetailsProps) => {
    const context = useOutletContext<{ pokemonSpecies: PokemonSpecies | null } | undefined>();
    const pokemonSpecies = propPokemon || context?.pokemonSpecies;

    const variety = (pokemonSpecies?.varieties?.[0] as PokemonVariety) || null;
    const speciesName = pokemonSpecies?.name ? capitalize(pokemonSpecies.name) : (variety?.name ? capitalize(variety.name) : "Pokemon");

    const baseStats = variety?.base_stats;
    const stats: HexStat[] = useMemo(
        () => baseStats ? STAT_CONFIG.map(stat => ({...stat, value: baseStats[stat.key]})) : [],
        [baseStats]
    );

    const totalStat = useMemo(() => stats.reduce((acc, curr) => acc + curr.value, 0), [stats]);

    if (!pokemonSpecies) {
        return (
            <div className="flex flex-col items-center justify-center h-full flex-1 text-center p-4">
                <p className="text-sky-800 dark:text-sky-200">No Pokemon Selected</p>
            </div>
        );
    }

    return (
        <section className="flex flex-col justify-between h-full flex-1 w-full font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2 md:p-1.5 min-h-0">
            {/* Header */}
            <div className="border-b border-sky-300 dark:border-sky-600/50 pb-1.5 mb-1.5 flex items-center justify-between shrink-0">
                <div>
                    <h1 className="text-lg sm:text-xl md:text-2xl font-black tracking-tight text-slate-900 dark:text-white flex items-center gap-2">
                        <span>{speciesName}</span>
                        <span className="text-sky-800 dark:text-sky-300 text-xs sm:text-sm md:text-base font-normal">Base Stats</span>
                    </h1>
                </div>
                <div className="text-right">
                    <span className="text-xs sm:text-xs uppercase text-sky-800 dark:text-sky-300 tracking-wider">Total</span>
                    <div className="text-base sm:text-lg md:text-xl font-extrabold text-amber-800 dark:text-amber-300">{baseStats ? totalStat : "—"}</div>
                </div>
            </div>

            {/* Traits & Physical Measurements: below md the chips wrap onto more rows (this screen scrolls
                vertically, so every chip stays reachable without a sideways swipe); from md up they share one row
                and wrap their text */}
            <div className="flex flex-wrap md:flex-nowrap gap-1 sm:gap-1.5 mb-1.5 shrink-0">
                <span
                    className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink font-semibold px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Weight: {((variety?.weight ?? 0) / 10).toFixed(1)} kg
                </span>
                <span
                    className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink font-semibold px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Height: {((variety?.height ?? 0) / 10).toFixed(1)} m
                </span>
                {pokemonSpecies.is_legendary && (
                    <span
                        className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink font-bold px-2.5 py-0.5 rounded-full bg-amber-500/20 text-amber-800 dark:text-amber-300 border border-amber-400/40">
                        Legendary
                    </span>
                )}
                {pokemonSpecies.is_mythical && (
                    <span
                        className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink font-bold px-2.5 py-0.5 rounded-full bg-purple-500/20 text-purple-700 dark:text-purple-300 border border-purple-400/40">
                        Mythical
                    </span>
                )}
                {pokemonSpecies.is_baby && (
                    <span
                        className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink font-bold px-2.5 py-0.5 rounded-full bg-pink-500/20 text-pink-700 dark:text-pink-300 border border-pink-400/40">
                        Baby
                    </span>
                )}
                <span
                    className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Hatch Cycles: {pokemonSpecies.hatch_counter ?? 20}
                </span>
                <span
                    className="text-xs whitespace-nowrap shrink-0 md:whitespace-normal md:shrink px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Gender Diff: {pokemonSpecies.has_gender_differences ? "Yes" : "No"}
                </span>
            </div>

            {/* Stats Hexagon */}
            <div
                className="flex flex-col flex-grow justify-center items-center bg-white/60 dark:bg-sky-900/40 rounded-xl p-2 sm:p-2.5 md:p-1 border border-sky-200 dark:border-sky-700/40">
                {stats.length === 0
                    ? <p className="text-sm text-sky-800 dark:text-sky-200 text-center">Stats unavailable</p>
                    : <StatHexagon stats={stats}/>}
            </div>
        </section>
    );
};
