import {FC} from "react";
import {capitalize} from "lodash";
import {FunnelIcon, XMarkIcon} from "@heroicons/react/24/outline";
import {useSearchParams} from "react-router-dom";
import {useMoveTypes} from "@/query/hooks/useMoveTypes.ts";

export interface FilterChipProps {
    /** Number of Pokémon matching the filter. */
    total?: number;
    onClear: () => void;
}

/**
 * FilterChip shows the active name/type filter, e.g. "Filtered: char · Fire (3)",
 * with a button to clear it. It renders nothing when no filter is set.
 */
export const FilterChip: FC<FilterChipProps> = ({total, onClear}) => {
    const [searchParams] = useSearchParams();
    const moveTypes = useMoveTypes();

    const name = searchParams.get("pokemonName");
    const typeId = searchParams.get("pokemonTypeId");
    if (!name && !typeId) return null;

    const typeName = typeId ? moveTypes.find(t => t.id === parseInt(typeId, 10))?.name : undefined;
    const label = [name ? `“${name}”` : null, typeName ? capitalize(typeName) : null].filter(Boolean).join(" · ");

    return (
        <div
            data-testid="filter-chip"
            className="flex items-center justify-between gap-2 shrink-0 mb-1.5 pl-3 rounded-full bg-amber-400 text-slate-950 font-mono text-sm font-bold">
            <span className="flex items-center gap-1.5 min-w-0">
                <FunnelIcon className="w-4 h-4 shrink-0" aria-hidden="true"/>
                <span className="truncate">Filtered: {label || "…"}</span>
                {total !== undefined && <span className="shrink-0 font-normal">({total})</span>}
            </span>
            <button
                type="button"
                aria-label="Clear filter"
                title="Clear filter"
                onClick={onClear}
                className="shrink-0 flex items-center justify-center h-11 w-11 md:h-8 md:w-8 rounded-full hover:bg-amber-300 focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-900"
            >
                <XMarkIcon className="w-5 h-5" aria-hidden="true"/>
            </button>
        </div>
    );
};
