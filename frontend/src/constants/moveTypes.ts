import {MoveType} from "@/models/pokemon.ts";

/** Types no regular Pokémon has as its own type; listed apart, after the rest. */
export const SPECIAL_TYPE_NAMES = ["stellar", "shadow", "unknown"];

/**
 * groupMoveTypes sorts types A–Z and splits off the special ones (Stellar, Shadow,
 * Unknown) so pickers can show them last.
 */
export function groupMoveTypes(types: MoveType[]): { main: MoveType[], special: MoveType[] } {
    const sorted = [...types].sort((a, b) => a.name.localeCompare(b.name));
    return {
        main: sorted.filter(t => !SPECIAL_TYPE_NAMES.includes(t.name)),
        special: sorted.filter(t => SPECIAL_TYPE_NAMES.includes(t.name)),
    };
}
