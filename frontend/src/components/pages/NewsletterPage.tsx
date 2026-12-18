import {FormEvent, useEffect, useRef, useState} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";
import {ArrowLeftIcon, EnvelopeIcon} from "@heroicons/react/24/outline";
import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {useConfirmNewsletter, useSubscribe, useUnsubscribe} from "@/query/hooks/useNewsletter.ts";
import {SubscribeForm} from "../newsletter/SubscribeForm.tsx";
import {TokenResult} from "../newsletter/TokenResult.tsx";
import {TokenAction} from "../newsletter/types.ts";

/**
 * NewsletterPage signs people up for the weekly Pokémon of the Week email, and
 * handles the confirmation (?confirm=) and unsubscribe (?unsubscribe=) links
 * from those emails. The links land here instead of on the API so that mail
 * scanners, which only fetch URLs, can't confirm or unsubscribe anyone.
 */
export function NewsletterPage() {
    const [searchParams] = useSearchParams();
    const navigate = useNavigate();
    const confirmToken = searchParams.get("confirm");
    const unsubscribeToken = searchParams.get("unsubscribe");
    const action: TokenAction | null = confirmToken ? "confirm" : unsubscribeToken ? "unsubscribe" : null;
    const token = confirmToken ?? unsubscribeToken ?? "";

    const subscribe = useSubscribe();
    const confirm = useConfirmNewsletter();
    const unsubscribe = useUnsubscribe();
    const tokenMutation = action === "unsubscribe" ? unsubscribe : confirm;
    const [email, setEmail] = useState("");

    // The page owns the request, not the screen: the Pokédex remounts its screens
    // when it swaps layouts, and StrictMode runs effects twice. One click, one POST.
    const sentToken = useRef<string | null>(null);
    const {mutate: runTokenAction} = tokenMutation;
    useEffect(() => {
        if (!action || sentToken.current === token) return;
        sentToken.current = token;
        runTokenAction(token);
    }, [action, token, runTokenAction]);

    const onSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (subscribe.isPending) return;
        subscribe.mutate(email.trim());
    };

    const screen = action ? (
        <TokenResult action={action} mutation={tokenMutation}/>
    ) : (
        <SubscribeForm email={email} onEmailChange={setEmail} onSubmit={onSubmit} mutation={subscribe}/>
    );

    return (
        <Pokedex>
            <Pokedex.LeftScreen label="About the newsletter">
                <About/>
            </Pokedex.LeftScreen>
            <Pokedex.LeftControls statusText="MAIL" statusLabel="Mode"/>
            <Pokedex.RightScreen label="Newsletter sign-up" size={"large"}>
                {screen}
            </Pokedex.RightScreen>
            <Pokedex.KeyboardButtons size={"small"}>
                <div className="flex items-center justify-between w-full gap-2">
                    <Pokedex.DualPillVents className="hidden sm:flex short:hidden flex-shrink-0"/>
                    <Pokedex.KeyboardButton
                        prefixIcon={<ArrowLeftIcon className="w-4 h-4"/>}
                        variant="silver"
                        className="flex-1"
                        onClick={() => navigate("/pokemon/stats")}
                    >
                        Back to Pokédex
                    </Pokedex.KeyboardButton>
                </div>
            </Pokedex.KeyboardButtons>
        </Pokedex>
    );
}

function About() {
    return (
        <div className="flex flex-col gap-2 sm:gap-3 font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2">
            <h1 className="text-lg sm:text-xl font-bold flex items-center gap-2 border-b border-sky-600/50 pb-1.5">
                <EnvelopeIcon className="w-5 h-5 text-amber-800 dark:text-amber-400 shrink-0"/>
                <span>Pokémon of the Week</span>
            </h1>
            <p className="text-xs sm:text-sm leading-relaxed">
                Every Monday we pick a random Pokémon and email you its fact sheet.
            </p>
            <ul className="text-xs sm:text-sm leading-relaxed list-disc pl-5 space-y-1 text-slate-900 dark:text-sky-100">
                <li>Artwork, type, size and abilities</li>
                <li>Base stats at a glance</li>
                <li>A Pokédex entry, fun facts and a battle tip</li>
            </ul>
            <p className="text-xs sm:text-xs text-sky-800 dark:text-sky-200/80 leading-relaxed">
                The facts and stats come straight from PokeDB. The fun facts and tips are written by an AI model from
                that data. One email a week, and every email has an unsubscribe link.
            </p>
        </div>
    );
}
