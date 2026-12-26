import {http, HttpResponse} from "msw";
import {Account, ProfileRequest} from "@/models/account.ts";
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

export const MOCK_ACCOUNT: Account = {
    email: "ash@example.com", createdAt: "2026-01-05T12:00:00Z", newsletter: "none", hasPassword: true, providers: [],
    displayName: "", avatar: null, favorite: null,
};

export const handlers = [
    // Account: nobody is signed in; "pikachu-123" is the password; "good" is a
    // valid link token and "expired" an old one.
    http.get("/api/v1/account", () =>
        HttpResponse.json({message: "Sign in to see your account."}, {status: 401})),
    http.get("/api/v1/account/providers", () => HttpResponse.json({providers: ["google", "github"]})),
    http.post("/api/v1/account/register", () =>
        HttpResponse.json({message: "Check your inbox for a link to choose your password."}, {status: 202})),
    http.post("/api/v1/account/password-reset", () =>
        HttpResponse.json({message: "If that address has an account, we've emailed it a reset link."}, {status: 202})),
    http.post("/api/v1/account/login", async ({request}) => {
        const {email, password} = await request.json() as { email: string; password: string };
        if (password !== "pikachu-123") {
            return HttpResponse.json({message: "Wrong email or password."}, {status: 401});
        }
        return HttpResponse.json({...MOCK_ACCOUNT, email});
    }),
    http.post("/api/v1/account/password", async ({request}) => {
        const {token, password} = await request.json() as { token: string; password: string };
        if (token === "expired") {
            return HttpResponse.json({message: "This link expired. Ask for a new one."}, {status: 410});
        }
        if (token !== "good") {
            return HttpResponse.json({message: "This link is invalid or was already used."}, {status: 400});
        }
        if (password.length < 8) {
            return HttpResponse.json({message: "Choose a password of 8 to 128 characters."}, {status: 400});
        }
        return HttpResponse.json(MOCK_ACCOUNT);
    }),
    http.post("/api/v1/account/logout", () => HttpResponse.json({message: "You're signed out."})),
    http.put("/api/v1/account/newsletter", async ({request}) => {
        const {subscribed} = await request.json() as { subscribed: boolean };
        return HttpResponse.json({...MOCK_ACCOUNT, newsletter: subscribed ? "subscribed" : "unsubscribed"});
    }),
    http.put("/api/v1/account/profile", async ({request}) => {
        const body = await request.json() as ProfileRequest;
        const chosen = (id: number | null) => id === null ? null
            : {id, name: `species-${id}`, spriteUrl: `/api/v1/assets/sprites/${id}.png`};
        return HttpResponse.json({
            ...MOCK_ACCOUNT, displayName: body.displayName,
            avatar: chosen(body.avatarSpeciesId), favorite: chosen(body.favoriteSpeciesId),
        });
    }),
    http.put("/api/v1/account/password", async ({request}) => {
        const {currentPassword} = await request.json() as { currentPassword?: string };
        if (currentPassword === "wrong-password") {
            return HttpResponse.json({message: "That password is wrong."}, {status: 401});
        }
        return HttpResponse.json(MOCK_ACCOUNT);
    }),
    http.post("/api/v1/account/email", async ({request}) => {
        const {email} = await request.json() as { email: string };
        return HttpResponse.json({...MOCK_ACCOUNT, pendingEmail: email}, {status: 202});
    }),
    http.post("/api/v1/account/email/confirm", async ({request}) => {
        const {token} = await request.json() as { token: string };
        return token === "good"
            ? HttpResponse.json({message: "Your account now uses this email address."})
            : HttpResponse.json({message: "Another account already uses that address."}, {status: 409});
    }),
    http.delete("/api/v1/account/email", () => HttpResponse.json(MOCK_ACCOUNT)),
    http.post("/api/v1/account/identities/:provider", async ({request}) => {
        const {password} = await request.json() as { password?: string };
        return password === "wrong-password"
            ? HttpResponse.json({message: "That password is wrong."}, {status: 401})
            : HttpResponse.json({url: "#linking"});
    }),
    http.delete("/api/v1/account/identities/:provider", () => HttpResponse.json(MOCK_ACCOUNT)),
    http.delete("/api/v1/account", async ({request}) => {
        const {password, email} = await request.json() as { password?: string; email?: string };
        if (password !== "pikachu-123" && email !== MOCK_ACCOUNT.email) {
            return HttpResponse.json({message: "That password is wrong."}, {status: 401});
        }
        return HttpResponse.json({message: "Your account is deleted."});
    }),
    // Newsletter: "bad" addresses and tokens fail; "expired" tokens are too old.
    http.post("/api/v1/newsletter/subscribe", async ({request}) => {
        const {email} = await request.json() as { email: string };
        if (!email.includes("@") || email.startsWith("bad")) {
            return HttpResponse.json({message: "Enter one valid email address."}, {status: 400});
        }
        return HttpResponse.json({message: "Check your inbox for a confirmation link."}, {status: 202});
    }),
    http.post("/api/v1/newsletter/confirm", async ({request}) => {
        const {token} = await request.json() as { token: string };
        if (token === "expired") {
            return HttpResponse.json({message: "This confirmation link expired. Sign up again to get a new one."}, {status: 410});
        }
        if (token !== "good") {
            return HttpResponse.json({message: "This confirmation link is invalid."}, {status: 400});
        }
        return HttpResponse.json({message: "You're subscribed! Look out for the next Pokémon of the Week."});
    }),
    http.post("/api/v1/newsletter/unsubscribe", async ({request}) => {
        const {token} = await request.json() as { token: string };
        if (token !== "good") {
            return HttpResponse.json({message: "This unsubscribe link is invalid."}, {status: 400});
        }
        return HttpResponse.json({message: "You're unsubscribed and won't get any more emails."});
    }),
    http.get("/api/v1/type", () => {
        return HttpResponse.json(mockMoveTypeResponse);
    }),
    http.get("/api/v1/pokemon", ({request}) => {
        const url = new URL(request.url);
        const page = parseInt(url.searchParams.get("page") ?? "1", 10) || 1;
        const pageSizeParam = url.searchParams.get("pageSize");
        const pageSize = pageSizeParam ? (parseInt(pageSizeParam, 10) || 6) : 6;
        const name = url.searchParams.get("pokemonName")?.toLowerCase();
        const typeId = parseInt(url.searchParams.get("pokemonTypeId") ?? "", 10);
        const matches = mockPokemonResponse.pokemon.filter(p =>
            (!name || p.name.includes(name)) &&
            (!typeId || p.varieties.some(v => v.primary_type_id === typeId || v.secondary_type_id === typeId))
        );
        const start = (page - 1) * pageSize;
        const end = start + pageSize;
        const pagedPokemon = matches.slice(start, end);

        return HttpResponse.json({
            ...mockPokemonResponse,
            page,
            pageSize,
            total: matches.length,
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
