import {useCallback, useEffect, useRef, useState} from "react";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {QUERY_KEYS} from "@/query/constants.ts";
import {useLoaderData, useSearchParams} from "react-router-dom";
import {loader} from "@/loaders/pokemon.ts";
import {PokemonSpecies} from "@/models/pokemon.ts";
import {getPokemonQueryOptions} from "@/query/keyFactories.ts";
import {prefetchPokemonHelper} from "@/query/helpers/prefetchPokemonHelper.ts";
import {DEFAULT_DESKTOP_PAGE_SIZE, DEFAULT_MOBILE_PAGE_SIZE, normalizePageSize} from "@/query/api/pokemon.ts";
import {useIsDesktop} from "@/hooks/useMediaQuery.ts";


export const usePokemon = () => {

    const [searchParams, setSearchParams] = useSearchParams();
    const currentPage = Math.max(1, parseInt(searchParams.get("page") ?? "1", 10) || 1);
    const pokemonName = searchParams.get("pokemonName") ?? undefined
    const pokemonTypeId = searchParams.get("pokemonTypeId") ?? undefined

    const isMobile = !useIsDesktop();

    const rawPageSize = searchParams.get("pageSize");
    const defaultPageSize = isMobile ? DEFAULT_MOBILE_PAGE_SIZE : DEFAULT_DESKTOP_PAGE_SIZE;
    const pageSize = rawPageSize ? normalizePageSize(rawPageSize, defaultPageSize) : defaultPageSize;
    const loaderData = useLoaderData() as Awaited<
        ReturnType<ReturnType<typeof loader>>> | undefined
    // The loader can't know the viewport, so its page is only usable when the page sizes agree.
    const initialData = loaderData?.pokemonData?.pageSize === pageSize ? loaderData.pokemonData : undefined


    const queryClient = useQueryClient()


    const {data = {pokemon: [], total: 0, pageSize: defaultPageSize}, isFetching} = useQuery({
        ...getPokemonQueryOptions(currentPage, pokemonName, pokemonTypeId, pageSize),
        initialData: initialData
    })

    const effectivePageSize = normalizePageSize(data.pageSize || pageSize, defaultPageSize);
    const totalPages = Math.max(1, Math.ceil((data.total || 0) / effectivePageSize));

    const [currentPokemon, setCurrentPokemon] = useState<PokemonSpecies | undefined>(data.pokemon[0])


    // A page change selects the new page's first Pokémon, except stepping back one Pokémon from the first of a page,
    // which should land on the previous page's last. This holds the page whose last Pokémon to select; it is cleared
    // once a Pokémon on that page is selected, because the effect below can run more than once before that happens.
    const selectLastOnPageRef = useRef<number | null>(null);

    // A pending "select last" belongs to the result set it was made for: drop it when the filters change
    // (Apply, Reset or a URL), so a later visit to that page number opens on its first Pokémon as usual.
    useEffect(() => {
        selectLastOnPageRef.current = null;
    }, [pokemonName, pokemonTypeId]);

    const goToPreviousPage = useCallback((select: "first" | "last") => {
        if (currentPage <= 1) return;
        selectLastOnPageRef.current = select === "last" ? currentPage - 1 : null;
        setSearchParams((params) => {
            params.set("page", (currentPage - 1).toString())
            return params;
        })
    }, [currentPage, setSearchParams]);

    // Previous page, selecting its first Pokémon (D-pad Up, the filter results' page arrows).
    const handlePrevious = useCallback(() => goToPreviousPage("first"), [goToPreviousPage]);

    // Previous page, selecting its last Pokémon: the step before the first Pokémon of a page.
    const handlePreviousToLast = useCallback(() => goToPreviousPage("last"), [goToPreviousPage]);

    const handleNext = useCallback(() => {
        if (currentPage >= totalPages) return
        selectLastOnPageRef.current = null;
        setSearchParams((params) => {
            params.set("page", (currentPage + 1).toString())
            return params;
        })
    }, [currentPage, totalPages, setSearchParams])

    const handlePokemonSelect = (pokemonId: number) => {
        const pokemon = data.pokemon.find(p => p.id === pokemonId) ?? data.pokemon[0]
        setCurrentPokemon(pokemon)
    };

    const resetFilters = () => {
        setSearchParams(params => {
            params.set("page", "1")
            params.delete("pokemonName")
            params.delete("pokemonTypeId")
            params.delete("pokemonId")
            return params;
        })
        queryClient.invalidateQueries({queryKey: [QUERY_KEYS.pokemon]})
    }


    const refresh = () => {
        queryClient.invalidateQueries({queryKey: [QUERY_KEYS.pokemon]})
    }

    useEffect(() => {
        const selectLast = selectLastOnPageRef.current === currentPage;
        if (currentPokemon && data.pokemon.find(p => p.id === currentPokemon.id)) {
            if (selectLast) selectLastOnPageRef.current = null;
            setSearchParams((params) => {
                params.set("pokemonId", currentPokemon.id.toString())
                return params
            })
        } else {
            setCurrentPokemon(selectLast ? data.pokemon[data.pokemon.length - 1] : data.pokemon[0])
        }

    }, [currentPokemon, currentPage, data.pokemon, setSearchParams]);

    useEffect(() => {
        if (data.total === 0) return;
        if (data.total <= effectivePageSize) return;

        if (currentPage < totalPages) {
            prefetchPokemonHelper(queryClient, currentPage + 1, pokemonName, pokemonTypeId, effectivePageSize);
        }

        if (currentPage > 1) {
            prefetchPokemonHelper(queryClient, currentPage - 1, pokemonName, pokemonTypeId, effectivePageSize);
        }

    }, [queryClient, data.total, effectivePageSize, totalPages, currentPage, pokemonName, pokemonTypeId])

    return {
        pokemon: data.pokemon,
        handleNext,
        handlePrevious,
        handlePreviousToLast,
        currentPage,
        total: data.total,
        pageSize: effectivePageSize,
        totalPages,
        currentPokemon,
        handlePokemonSelect,
        setSearchParams,
        resetFilters,
        refresh,
        isFetching
    }
}
