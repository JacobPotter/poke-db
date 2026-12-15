import {FormEvent, ReactNode, useEffect, useId, useRef, useState} from "react";
import {Link, useNavigate, useSearchParams} from "react-router-dom";
import {UseMutationResult} from "@tanstack/react-query";
import {ArrowLeftIcon, CheckCircleIcon, EnvelopeIcon, ExclamationTriangleIcon} from "@heroicons/react/24/outline";
import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {useConfirmNewsletter, useSubscribe, useUnsubscribe} from "@/query/hooks/useNewsletter.ts";
import {newsletterErrorMessage} from "@/query/api/newsletter.ts";
import {MessageResponse} from "@/models/newsletter.ts";

type TokenAction = "confirm" | "unsubscribe";

type Mutation = UseMutationResult<MessageResponse, Error, string>;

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

    // The Pokédex renders each screen twice (desktop and mobile), so the page
    // owns the request: one link click, one POST, even under StrictMode.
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
            <Pokedex.LeftScreen>
                <About/>
            </Pokedex.LeftScreen>
            <Pokedex.LeftControls statusText="MAIL" statusLabel="Mode"/>
            <Pokedex.RightScreen size={"large"}>
                {screen}
            </Pokedex.RightScreen>
            <Pokedex.KeyboardButtons size={"small"}>
                <div className="flex items-center justify-between w-full gap-2">
                    <Pokedex.DualPillVents className="hidden sm:flex flex-shrink-0"/>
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
        <div className="flex flex-col gap-2 sm:gap-3 font-mono text-sky-50 p-1 sm:p-2">
            <h1 className="text-lg sm:text-xl font-bold flex items-center gap-2 border-b border-sky-600/50 pb-1.5">
                <EnvelopeIcon className="w-5 h-5 text-amber-400 shrink-0"/>
                <span>Pokémon of the Week</span>
            </h1>
            <p className="text-xs sm:text-sm leading-relaxed">
                Every Monday we pick a random Pokémon and email you its fact sheet.
            </p>
            <ul className="text-xs sm:text-sm leading-relaxed list-disc pl-5 space-y-1 text-sky-100">
                <li>Artwork, type, size and abilities</li>
                <li>Base stats at a glance</li>
                <li>A Pokédex entry, fun facts and a battle tip</li>
            </ul>
            <p className="text-[11px] sm:text-xs text-sky-200/80 leading-relaxed">
                The facts and stats come straight from PokeDB. The fun facts and tips are written by a small AI model from
                that data. One email a week, and every email has an unsubscribe link.
            </p>
        </div>
    );
}

interface SubscribeFormProps {
    email: string;
    onEmailChange: (email: string) => void;
    onSubmit: (e: FormEvent<HTMLFormElement>) => void;
    mutation: Mutation;
}

function SubscribeForm({email, onEmailChange, onSubmit, mutation}: SubscribeFormProps) {
    // Each copy of the screen needs its own input id.
    const inputId = useId();

    if (mutation.isSuccess) {
        return <Result ok title="Almost there!" message={mutation.data.message}/>;
    }

    return (
        <form onSubmit={onSubmit}
              className="flex flex-col justify-center gap-3 h-full w-full font-mono text-sky-50 p-1 sm:p-2">
            <h2 className="text-base sm:text-lg font-bold">Get it in your inbox</h2>
            <div className="flex flex-col gap-1">
                <label htmlFor={inputId} className="text-xs sm:text-sm font-semibold text-sky-200">
                    Email address
                </label>
                <input
                    id={inputId}
                    name="email"
                    type="email"
                    required
                    autoComplete="email"
                    placeholder="trainer@example.com"
                    value={email}
                    onChange={(e) => onEmailChange(e.target.value)}
                    aria-invalid={mutation.isError}
                    className="w-full bg-sky-900/80 border border-sky-600/60 focus:border-amber-400 focus:ring-2 focus:ring-amber-400/40 text-white placeholder-sky-400/50 p-1.5 sm:p-2 rounded-xl text-xs sm:text-sm font-mono shadow-inner outline-none transition-all"
                />
            </div>
            {mutation.isError && (
                <p role="alert" className="text-xs sm:text-sm text-amber-300 flex items-start gap-1.5">
                    <ExclamationTriangleIcon className="w-4 h-4 shrink-0 mt-0.5"/>
                    <span>{newsletterErrorMessage(mutation.error)}</span>
                </p>
            )}
            <button
                type="submit"
                disabled={mutation.isPending}
                className="py-2 px-3 bg-amber-400 hover:bg-amber-300 active:scale-98 disabled:opacity-60 disabled:cursor-wait text-slate-950 font-bold uppercase tracking-wider rounded-xl shadow-md transition-all text-xs sm:text-sm"
            >
                {mutation.isPending ? "Sending…" : "Subscribe"}
            </button>
            <p className="text-[11px] text-sky-200/70">
                We'll email you a link to confirm. You won't get anything else until you click it.
            </p>
        </form>
    );
}

const TOKEN_COPY: Record<TokenAction, { pending: string; ok: string; failed: string }> = {
    confirm: {pending: "Confirming your subscription…", ok: "Subscribed!", failed: "Couldn't confirm"},
    unsubscribe: {pending: "Unsubscribing…", ok: "Unsubscribed", failed: "Couldn't unsubscribe"},
};

function TokenResult({action, mutation}: { action: TokenAction; mutation: Mutation }) {
    const copy = TOKEN_COPY[action];
    if (mutation.isSuccess) {
        return <Result ok title={copy.ok} message={mutation.data.message}/>;
    }
    if (mutation.isError) {
        return (
            <Result title={copy.failed} message={newsletterErrorMessage(mutation.error)}>
                <Link to="/newsletter" className="underline text-amber-300 hover:text-amber-200">
                    Sign up again
                </Link>
            </Result>
        );
    }
    return (
        <div role="status" className="flex items-center justify-center h-full font-mono text-sky-50 text-sm animate-pulse">
            {copy.pending}
        </div>
    );
}

interface ResultProps {
    ok?: boolean;
    title: string;
    message: string;
    children?: ReactNode;
}

function Result({ok = false, title, message, children}: ResultProps) {
    const Icon = ok ? CheckCircleIcon : ExclamationTriangleIcon;
    return (
        <div role={ok ? "status" : "alert"}
             className="flex flex-col items-center justify-center text-center gap-2 h-full font-mono text-sky-50 p-2">
            <Icon className={`w-10 h-10 ${ok ? "text-emerald-300" : "text-amber-300"}`}/>
            <h2 className="text-base sm:text-lg font-bold">{title}</h2>
            <p className="text-xs sm:text-sm text-sky-100">{message}</p>
            {children}
        </div>
    );
}
