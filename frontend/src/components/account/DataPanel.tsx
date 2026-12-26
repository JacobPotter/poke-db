import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account} from "@/models/account.ts";
import {Field, FormError, PANEL, SECONDARY_BUTTON, SECTION, SECTION_TITLE} from "./Field.tsx";
import {AccountPanels} from "./useAccountPanels.ts";

export interface DataPanelProps {
    account: Account;
    panels: AccountPanels;
}

/** DataPanel downloads the account's data and deletes the account. */
export function DataPanel({account, panels: {deletion}}: DataPanelProps) {
    const {mutation} = deletion;
    return (
        <div className={PANEL}>
            <section className="flex flex-col gap-1.5">
                <h2 className={SECTION_TITLE}>Your data</h2>
                <p className="text-xs sm:text-sm">
                    Download everything PokeDB stores about you: your profile, sign-ins and newsletter history.
                </p>
                <a href="/api/v1/account/export" download="pokedb-account.json"
                   className={`${SECONDARY_BUTTON} flex items-center justify-center`}>
                    Download my data
                </a>
            </section>

            <section className={SECTION}>
                <h2 className={SECTION_TITLE}>Delete account</h2>
                {deletion.open ? (
                    <form onSubmit={deletion.onSubmit} className="flex flex-col gap-2">
                        <p className="text-xs sm:text-sm">
                            This deletes your account and your newsletter subscription for good. Enter your{" "}
                            {account.hasPassword ? "password" : "email address"} to confirm.
                        </p>
                        {account.hasPassword ? (
                            <Field label="Password" type="password" name="delete-password"
                                   autoComplete="current-password" value={deletion.confirm}
                                   onChange={deletion.setConfirm} invalid={mutation.isError}/>
                        ) : (
                            <Field label="Email address" type="email" name="delete-email" autoComplete="off"
                                   value={deletion.confirm} onChange={deletion.setConfirm}
                                   invalid={mutation.isError} placeholder={account.email}/>
                        )}
                        {mutation.isError && <FormError message={apiErrorMessage(mutation.error)}/>}
                        <div className="flex gap-2">
                            <button type="submit" disabled={mutation.isPending}
                                    className="flex-1 min-h-11 md:min-h-[auto] py-1.5 px-3 bg-red-700 dark:bg-red-600 hover:bg-red-500 disabled:opacity-60 disabled:cursor-wait text-white font-bold rounded-xl transition-all text-xs sm:text-sm">
                                {mutation.isPending ? "Deleting…" : "Delete my account"}
                            </button>
                            <button type="button" onClick={deletion.cancel} className={SECONDARY_BUTTON}>
                                Cancel
                            </button>
                        </div>
                    </form>
                ) : (
                    <button type="button" onClick={deletion.start} className={SECONDARY_BUTTON}>
                        Delete account…
                    </button>
                )}
            </section>
        </div>
    );
}
