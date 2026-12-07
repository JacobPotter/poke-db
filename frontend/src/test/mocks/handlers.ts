import {http, HttpResponse} from "msw";
import {mockMoveTypeResponse} from "@/test/mocks/moveTypes.ts";

import mockPokemonResponse from "@/test/fixtures/pokemon_page_1.json"
import mockEeveeResponse from '@/test/fixtures/eevee_chain.json'
import mockEvolutionChainResponse from "@/test/fixtures/ivysaur_chain.json"
import {EEVEE_EVOLUTIONS} from "@/constants/evolutions.ts";


// 1x1 transparent PNG returned for every mocked image asset.
const TRANSPARENT_PNG = Uint8Array.from(
    atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="),
    (c) => c.charCodeAt(0),
)

export const handlers = [
    http.get("/api/v1/type", () => {
        return HttpResponse.json(mockMoveTypeResponse);
    }),
    http.get("/api/v1/pokemon", ({request}) => {
        const url = new URL(request.url);
        const page = parseInt(url.searchParams.get("page") ?? "1", 10) || 1;
        const pageSizeParam = url.searchParams.get("pageSize");
        const pageSize = pageSizeParam ? (parseInt(pageSizeParam, 10) || 6) : 6;
        const start = (page - 1) * pageSize;
        const end = start + pageSize;
        const pagedPokemon = mockPokemonResponse.pokemon.slice(start, end);

        return HttpResponse.json({
            ...mockPokemonResponse,
            page,
            pageSize,
            total: mockPokemonResponse.pokemon.length,
            pokemon: pagedPokemon
        });
    }),
    http.get("/api/v1/evolution/chain/:id", (responseResolver) => {
        const url = responseResolver.request.url
        const pokemonId = url.split("/").pop() ?? "1"

        if (EEVEE_EVOLUTIONS.includes(parseInt(pokemonId))) {
            return HttpResponse.json(mockEeveeResponse)
        } else {
            return HttpResponse.json(mockEvolutionChainResponse);
        }

    }),
    // Static assets (sprites, type icons, cries) are served by the API from MinIO.
    http.get("/api/v1/assets/*", ({request}) => {
        if (request.url.endsWith(".png")) {
            return new HttpResponse(TRANSPARENT_PNG, {headers: {"Content-Type": "image/png"}})
        }
        return new HttpResponse(null, {status: 404})
    })
];
