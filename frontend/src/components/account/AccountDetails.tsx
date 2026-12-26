import {UseMutationResult} from "@tanstack/react-query";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account, DeleteAccountRequest, NewsletterState} from "@/models/account.ts";
import {MessageResponse} from "@/models/newsletter.ts";
import {Field, FormError, PRIMARY_BUTTON, SECONDARY_BUTTON} from "./Field.tsx";
import {PROVIDER_LABELS} from "./providers.ts";
import {SubmitHandler} from "./types.ts";

const NEWSLETTER_COPY: Record<NewsletterState, string> = {
    none: "You don't get Pokémon of the Week.",
    pending: "You signed up for Pokémon of the Week but haven't confirmed. Subscribe here to start now.",
    subscribed: "You get Pokémon of the Week every Monday.",
    unsubscribed: "You unsubscribed from Pokémon of the Week.",
};

export interface AccountDetailsProps {
    account: Account;
    newsletter: UseMutationResult<Account, Error, boolean>;
    logout: UseMutationResult<MessageResponse, Error, void>;
    onToggleNewsletter: () => void;
    onLogout: () => void;
    deleting: boolean;
    onStartDelete: () => void;
    onCancelDelete: () => void;
    /** The password, or the address of an account without one. */
    deleteConfirm: string;
    onDeleteConfirmChange: (value: string) => void;
    onDelete: SubmitHandler;
    deleteMutation: UseMutationResult<MessageResponse, Error, DeleteAccountRequest>;
}

/**
 * AccountDetails is the signed-in account: its address, its newsletter
 * subscription, sign-out and account deletion.
 */
export function AccountDetails(props: AccountDetailsProps) {
    const {account, newsletter, logout, deleteMutation} = props;
    const subscribed = account.newsletter === "subscribed";
    const since = new Date(account.createdAt).toLocaleDateString(undefined, {dateStyle: "long"});
    return (
        <div className="flex flex-col gap-3 min-h-full shrink-0 w-full font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2">
            <section className="flex flex-col gap-0.5">
                <h2 className="text-base sm:text-lg font-bold">Your account</h2>
                <p className="text-xs sm:text-sm break-all">{account.email}</p>
                <p className="text-xs text-sky-800 dark:text-sky-200/80">Member since {since}</p>
                {account.providers.length > 0 && (
                    <p className="text-xs text-sky-800 dark:text-sky-200/80">
                        Signs in with {account.providers.map((p) => PROVIDER_LABELS[p]).join(" and ")}
                    </p>
                )}
            </section>

            <section className="flex flex-col gap-1.5 border-t border-sky-600/50 pt-2">
                <h3 className="text-xs sm:text-sm font-bold text-sky-800 dark:text-sky-200">Newsletter</h3>
                <p className="text-xs sm:text-sm">{NEWSLETTER_COPY[account.newsletter]}</p>
                {newsletter.isError && <FormError message={apiErrorMessage(newsletter.error)}/>}
                <button type="button" onClick={props.onToggleNewsletter} disabled={newsletter.isPending}
                        className={subscribed ? SECONDARY_BUTTON : PRIMARY_BUTTON}>
                    {newsletter.isPending ? "Saving…" : subscribed ? "Unsubscribe" : "Subscribe"}
                </button>
            </section>

            <section className="flex flex-col gap-1.5 border-t border-sky-600/50 pt-2">
                {logout.isError && <FormError message={apiErrorMessage(logout.error)}/>}
                <button type="button" onClick={props.onLogout} disabled={logout.isPending}
                        className={SECONDARY_BUTTON}>
                    {logout.isPending ? "Signing out…" : "Sign out"}
                </button>
            </section>

            <section className="flex flex-col gap-1.5 border-t border-sky-600/50 pt-2">
                {props.deleting ? (
                    <form onSubmit={props.onDelete} className="flex flex-col gap-2">
                        <p className="text-xs sm:text-sm">
                            This deletes your account and your newsletter subscription for good. Enter your{" "}
                            {account.hasPassword ? "password" : "email address"} to confirm.
                        </p>
                        {account.hasPassword ? (
                            <Field label="Password" type="password" name="delete-password"
                                   autoComplete="current-password" value={props.deleteConfirm}
                                   onChange={props.onDeleteConfirmChange} invalid={deleteMutation.isError}/>
                        ) : (
                            <Field label="Email address" type="email" name="delete-email" autoComplete="off"
                                   value={props.deleteConfirm} onChange={props.onDeleteConfirmChange}
                                   invalid={deleteMutation.isError} placeholder={account.email}/>
                        )}
                        {deleteMutation.isError && <FormError message={apiErrorMessage(deleteMutation.error)}/>}
                        <div className="flex gap-2">
                            <button type="submit" disabled={deleteMutation.isPending}
                                    className="flex-1 min-h-11 md:min-h-[auto] py-1.5 px-3 bg-red-700 dark:bg-red-600 hover:bg-red-500 disabled:opacity-60 disabled:cursor-wait text-white font-bold rounded-xl transition-all text-xs sm:text-sm">
                                {deleteMutation.isPending ? "Deleting…" : "Delete my account"}
                            </button>
                            <button type="button" onClick={props.onCancelDelete} className={SECONDARY_BUTTON}>
                                Cancel
                            </button>
                        </div>
                    </form>
                ) : (
                    <button type="button" onClick={props.onStartDelete}
                            className="min-h-11 md:min-h-[auto] text-left text-xs underline text-sky-800 dark:text-sky-200/80 hover:text-amber-900 dark:hover:text-amber-200">
                        Delete account…
                    </button>
                )}
            </section>
        </div>
    );
}
