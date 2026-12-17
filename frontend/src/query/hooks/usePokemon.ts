import {useCallback, useEffect, useState} from "react";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {QUERY_KEYS} from "@/query/constants.ts";
import {useLoaderData, useSearchParams} from "react-router-dom";
import {loader} from "@/loaders/pokemon.ts";
import {PokemonSpecies} from "@/models/pokemon.ts";
import {getPokemonQueryOptions} from "@/query/keyFactories.ts";
import {prefetchPokemonHelper} from "@/query/helpers/prefetchPokemonHelper.ts";
import {DEFAULT_DESKTOP_PAGE_SIZE, DEFAULT_MOBILE_PAGE_SIZE, normalizePageSize} from "@/query/api/pokemon.ts";
import {DESKTOP_MEDIA_QUERY} from "@/constants/layout.ts";


export const usePokemon = () => {

    const [searchParams, setSearchParams] = useSearchParams();
    const currentPage = Math.max(1, parseInt(searchParams.get("page") ?? "1", 10) || 1);
    const pokemonName = searchParams.get("pokemonName") ?? undefined
    const pokemonTypeId = searchParams.get("pokemonTypeId") ?? undefined

    const [isMobile, setIsMobile] = useState<boolean>(() => {
        if (typeof window !== "undefined" && window.matchMedia) {
            return !window.matchMedia(DESKTOP_MEDIA_QUERY).matches;
        }
        return false;
    });

    useEffect(() => {
        if (typeof window === "undefined" || !window.matchMedia) return;
        const mediaQuery = window.matchMedia(DESKTOP_MEDIA_QUERY);
        const handler = (e: MediaQueryListEvent) => {
            setIsMobile(!e.matches);
        };
        setIsMobile(!mediaQuery.matches);
        mediaQuery.addEventListener("change", handler);
        return () => mediaQuery.removeEventListener("change", handler);
    }, []);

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


    const handlePrevious = useCallback(() => {
        if (currentPage <= 1) return;
        setSearchParams((params) => {
            params.set("page", (currentPage - 1).toString())
            return params;
        })
    }, [currentPage, setSearchParams]);

    const handleNext = useCallback(() => {
        if (currentPage >= totalPages) return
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
        if (currentPokemon && data.pokemon.find(p => p.id === currentPokemon.id)) {
            setSearchParams((params) => {
                params.set("pokemonId", currentPokemon.id.toString())
                return params
            })
        } else {
            setCurrentPokemon(data.pokemon[0])
        }

    }, [currentPokemon, data.pokemon, setSearchParams]);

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
