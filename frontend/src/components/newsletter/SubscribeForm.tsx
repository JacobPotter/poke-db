import {FormEvent, useId} from "react";
import {Link} from "react-router-dom";
import {ExclamationTriangleIcon} from "@heroicons/react/24/outline";
import {newsletterErrorMessage} from "@/query/api/newsletter.ts";
import {Result} from "./Result.tsx";
import {NewsletterMutation} from "./types.ts";

export interface SubscribeFormProps {
    email: string;
    onEmailChange: (email: string) => void;
    onSubmit: (e: FormEvent<HTMLFormElement>) => void;
    mutation: NewsletterMutation;
}

/**
 * SubscribeForm takes an email address for the newsletter. The page owns the
 * email and the mutation, so they survive the Pokédex swapping layouts on resize.
 */
export function SubscribeForm({email, onEmailChange, onSubmit, mutation}: SubscribeFormProps) {
    // Each copy of the screen needs its own input id.
    const inputId = useId();

    if (mutation.isSuccess) {
        return <Result ok title="Almost there!" message={mutation.data.message}/>;
    }

    return (
        <form onSubmit={onSubmit}
              className="flex flex-col justify-center gap-3 min-h-full shrink-0 w-full font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2">
            <h2 className="text-base sm:text-lg font-bold">Get it in your inbox</h2>
            <div className="flex flex-col gap-1">
                <label htmlFor={inputId} className="text-xs sm:text-sm font-semibold text-sky-800 dark:text-sky-200">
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
                    className="w-full bg-sky-100 dark:bg-sky-900/80 border border-sky-300 dark:border-sky-600/60 focus:border-amber-400 focus:ring-2 focus:ring-amber-400/40 text-slate-900 dark:text-white placeholder-sky-700 dark:placeholder-sky-400 p-1.5 sm:p-2 min-h-11 md:min-h-[auto] rounded-xl text-xs sm:text-sm font-mono shadow-inner outline-none transition-all"
                />
            </div>
            {mutation.isError && (
                <p role="alert" className="text-xs sm:text-sm text-amber-800 dark:text-amber-300 flex items-start gap-1.5">
                    <ExclamationTriangleIcon className="w-4 h-4 shrink-0 mt-0.5"/>
                    <span>{newsletterErrorMessage(mutation.error)}</span>
                </p>
            )}
            <button
                type="submit"
                disabled={mutation.isPending}
                className="min-h-11 md:min-h-[auto] py-2 px-3 bg-amber-400 hover:bg-amber-300 active:scale-98 disabled:opacity-60 disabled:cursor-wait text-slate-950 font-bold uppercase tracking-wider rounded-xl shadow-md transition-all text-xs sm:text-sm"
            >
                {mutation.isPending ? "Sending…" : "Subscribe"}
            </button>
            <p className="text-xs text-sky-800 dark:text-sky-200/70">
                We'll email you a link to confirm. You won't get anything else until you click it.
            </p>
            <p className="text-xs text-sky-800 dark:text-sky-200/70">
                Rather manage it from an account?{" "}
                <Link to="/account?mode=register" className="underline text-amber-800 dark:text-amber-300 hover:text-amber-900 dark:hover:text-amber-200">
                    Create one
                </Link>
            </p>
        </form>
    );
}
