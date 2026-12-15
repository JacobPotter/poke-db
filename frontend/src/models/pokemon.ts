export interface ListPokemonResponse {
    nextPage: string;
    page: number;
    pageSize: number;
    params: ListPokemonParams;
    pokemon: PokemonSpecies[];
    prevPage: string;
    total: number;
}

export interface PokemonSpecies {
    id: number;
    has_gender_differences: boolean;
    hatch_counter: number;
    is_baby: boolean;
    is_legendary: boolean;
    is_mythical: boolean;
    name: string;
    /** English category, e.g. "Seed Pokémon". */
    genus?: string;
    /** PokeAPI generation name, e.g. "generation-i". */
    generation?: string;
    habitat?: string;
    /** Distinct English Pokédex entries, newest first. Only on GET /pokemon/:id. */
    flavor_texts?: string[];
    varieties: Partial<PokemonVariety>[];
}

export interface BaseStats {
    hp: number;
    attack: number;
    defense: number;
    special_attack: number;
    special_defense: number;
    speed: number;
}

export interface PokemonAbility {
    slot: number;
    name: string;
    is_hidden: boolean;
}

export interface PokemonVariety {
    id: number;
    name: string;
    primary_type: MoveType;
    primary_type_id: number;
    secondary_type: MoveType | null;
    secondary_type_id: number | null;
    pokemon_species_id: number;
    sprite_url: string;
    /** Official artwork served from /api/v1/assets; empty when unavailable upstream. */
    artwork_url?: string;
    cry: string;
    weight: number;
    height: number;
    is_default: boolean;
    base_stats?: BaseStats;
    /** Only on GET /pokemon/:id. */
    abilities?: PokemonAbility[];
}


export interface MoveTypeResp {
    data: MoveType[]
    page: number
    pageSize: number
    total: number
}

export interface MoveType {
    id: number
    name: string
    double_damage_to?: number[]
    half_damage_to?: number[]
    no_damage_to?: number[]
    double_damage_from?: number[]
    half_damage_from?: number[]
    img_url?: string
    no_damage_from?: number[]
}

export interface ListPokemonParams {
    page?: number;
    pageSize?: number;
    pokemonName?: string | null
    pokemonTypeId?: number | null
}
