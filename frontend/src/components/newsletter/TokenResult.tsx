import {Link} from "react-router-dom";
import {newsletterErrorMessage} from "@/query/api/newsletter.ts";
import {Result} from "./Result.tsx";
import {NewsletterMutation, TokenAction} from "./types.ts";

const TOKEN_COPY: Record<TokenAction, { pending: string; ok: string; failed: string }> = {
    confirm: {pending: "Confirming your subscription…", ok: "Subscribed!", failed: "Couldn't confirm"},
    unsubscribe: {pending: "Unsubscribing…", ok: "Unsubscribed", failed: "Couldn't unsubscribe"},
};

export interface TokenResultProps {
    action: TokenAction;
    mutation: NewsletterMutation;
}

/** TokenResult shows the progress and outcome of a confirm or unsubscribe link. */
export function TokenResult({action, mutation}: TokenResultProps) {
    const copy = TOKEN_COPY[action];
    if (mutation.isSuccess) {
        return <Result ok title={copy.ok} message={mutation.data.message}/>;
    }
    if (mutation.isError) {
        return (
            <Result title={copy.failed} message={newsletterErrorMessage(mutation.error)}>
                <Link to="/newsletter" className="underline text-amber-800 dark:text-amber-300 hover:text-amber-900 dark:hover:text-amber-200">
                    Sign up again
                </Link>
            </Result>
        );
    }
    return (
        <div role="status" className="flex items-center justify-center h-full font-mono text-slate-900 dark:text-sky-50 text-sm animate-pulse">
            {copy.pending}
        </div>
    );
}
