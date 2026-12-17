import {BaseStats, PokemonSpecies, PokemonVariety} from "../../models/pokemon.ts";
import {useOutletContext} from "react-router-dom";
import {capitalize} from "lodash";
import {useMemo} from "react";
import {
    BoltIcon,
    FireIcon,
    HeartIcon,
    ShieldCheckIcon,
    ShieldExclamationIcon,
    SparklesIcon
} from "@heroicons/react/24/solid";

interface PokemonDetailsProps {
    pokemon?: PokemonSpecies | null;
}

interface StatItem {
    name: string;
    label: string;
    value: number;
    max: number;
    color: string;
    barColor: string;
    icon: typeof HeartIcon;
}

/** The highest base stat any Pokémon has (Blissey's HP), so bars compare across stats. */
const STAT_MAX = 255;
// Bars fill against 180, not 255: typical stats are 40–130 and almost none reach 255,
// so a 255 scale leaves every bar mostly empty. 180 and above draw as a full bar.
const BAR_SCALE = 180;

const STAT_CONFIG: (Omit<StatItem, "name" | "value"> & { key: keyof BaseStats })[] = [
    {key: "hp", label: "HP", max: STAT_MAX, color: "text-emerald-600 dark:text-emerald-400", barColor: "bg-emerald-500", icon: HeartIcon},
    {key: "attack", label: "Attack", max: STAT_MAX, color: "text-red-600 dark:text-red-400", barColor: "bg-red-500", icon: FireIcon},
    {key: "defense", label: "Defense", max: STAT_MAX, color: "text-amber-600 dark:text-amber-400", barColor: "bg-amber-500", icon: ShieldCheckIcon},
    {key: "special_attack", label: "Sp. Atk", max: STAT_MAX, color: "text-cyan-600 dark:text-cyan-400", barColor: "bg-cyan-400", icon: SparklesIcon},
    {key: "special_defense", label: "Sp. Def", max: STAT_MAX, color: "text-indigo-600 dark:text-indigo-400", barColor: "bg-indigo-400", icon: ShieldExclamationIcon},
    {key: "speed", label: "Speed", max: STAT_MAX, color: "text-pink-600 dark:text-pink-400", barColor: "bg-pink-500", icon: BoltIcon},
];

export const PokemonDetails = ({pokemon: propPokemon}: PokemonDetailsProps) => {
    const context = useOutletContext<{ pokemonSpecies: PokemonSpecies | null } | undefined>();
    const pokemonSpecies = propPokemon || context?.pokemonSpecies;

    const variety = (pokemonSpecies?.varieties?.[0] as PokemonVariety) || null;
    const speciesName = pokemonSpecies?.name ? capitalize(pokemonSpecies.name) : (variety?.name ? capitalize(variety.name) : "Pokemon");

    const baseStats = variety?.base_stats;
    const stats: StatItem[] = useMemo(
        () => baseStats ? STAT_CONFIG.map(({key, ...item}) => ({...item, name: key, value: baseStats[key]})) : [],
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
        <section className="flex flex-col justify-between h-full flex-1 w-full font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2 min-h-0">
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

            {/* Traits & Physical Measurements */}
            <div className="flex flex-wrap gap-1 sm:gap-1.5 mb-1.5 shrink-0">
                <span
                    className="text-sm font-semibold px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Weight: {((variety?.weight ?? 0) / 10).toFixed(1)} kg
                </span>
                <span
                    className="text-sm font-semibold px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Height: {((variety?.height ?? 0) / 10).toFixed(1)} m
                </span>
                {pokemonSpecies.is_legendary && (
                    <span
                        className="text-sm font-bold px-2.5 py-0.5 rounded-full bg-amber-500/20 text-amber-800 dark:text-amber-300 border border-amber-400/40">
                        Legendary
                    </span>
                )}
                {pokemonSpecies.is_mythical && (
                    <span
                        className="text-sm font-bold px-2.5 py-0.5 rounded-full bg-purple-500/20 text-purple-700 dark:text-purple-300 border border-purple-400/40">
                        Mythical
                    </span>
                )}
                {pokemonSpecies.is_baby && (
                    <span
                        className="text-sm font-bold px-2.5 py-0.5 rounded-full bg-pink-500/20 text-pink-700 dark:text-pink-300 border border-pink-400/40">
                        Baby
                    </span>
                )}
                <span
                    className="text-sm px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Hatch Cycles: {pokemonSpecies.hatch_counter ?? 20}
                </span>
                <span
                    className="text-sm px-2.5 py-0.5 rounded-full bg-sky-100 dark:bg-sky-900/60 text-sky-800 dark:text-sky-200 border border-sky-300 dark:border-sky-600/40">
                    Gender Diff: {pokemonSpecies.has_gender_differences ? "Yes" : "No"}
                </span>
            </div>

            {/* Stats Bars List */}
            <div
                className="flex flex-col gap-1 sm:gap-1.5 flex-grow justify-evenly bg-white/60 dark:bg-sky-900/40 rounded-xl p-2 sm:p-2.5 border border-sky-200 dark:border-sky-700/40 min-h-0">
                {stats.length === 0 && (
                    <p className="text-sm text-sky-800 dark:text-sky-200 text-center">Stats unavailable</p>
                )}
                {stats.map((stat) => {
                    const Icon = stat.icon;
                    const percent = Math.min(100, Math.round((stat.value / BAR_SCALE) * 100));
                    return (
                        <div key={stat.name} className="flex flex-col gap-0.5">
                            <div className="flex items-center justify-between text-xs sm:text-sm">
                                <div className="flex items-center gap-1.5 font-bold">
                                    <Icon className={`w-3.5 h-3.5 ${stat.color}`}/>
                                    <span>{stat.label}</span>
                                </div>
                                <div className="font-mono font-bold">
                                    <span className="text-slate-900 dark:text-white">{stat.value}</span>
                                    <span className="text-sky-800 dark:text-sky-300/60 text-xs ml-1">/{stat.max}</span>
                                </div>
                            </div>
                            <div
                                className="w-full bg-sky-100 dark:bg-sky-950/80 rounded-full h-2 sm:h-2.5 overflow-hidden border border-sky-200 dark:border-sky-800/60 p-0.5">
                                <div
                                    style={{width: `${percent}%`}}
                                    className={`h-full rounded-full ${stat.barColor} transition-all duration-500 shadow-sm`}
                                ></div>
                            </div>
                        </div>
                    );
                })}
            </div>
        </section>
    );
};
