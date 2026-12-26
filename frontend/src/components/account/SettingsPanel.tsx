import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account, NewsletterState, ProviderName} from "@/models/account.ts";
import {Field, FormError, FormNote, PANEL, PRIMARY_BUTTON, SECONDARY_BUTTON, SECTION, SECTION_TITLE} from "./Field.tsx";
import {ProviderIcon} from "./ProviderIcon.tsx";
import {PROVIDER_LABELS} from "./providers.ts";
import {AccountPanels} from "./useAccountPanels.ts";

const NEWSLETTER_COPY: Record<NewsletterState, string> = {
    none: "You don't get Pokémon of the Week.",
    pending: "You signed up for Pokémon of the Week but haven't confirmed. Subscribe here to start now.",
    subscribed: "You get Pokémon of the Week every Monday.",
    unsubscribed: "You unsubscribed from Pokémon of the Week.",
};

export interface SettingsPanelProps {
    account: Account;
    panels: AccountPanels;
    /** The sign-in providers the server has configured. */
    providers: ProviderName[];
    /** Why linking a provider just failed. */
    providerError?: string;
}

/** SettingsPanel changes the newsletter, email address, password and linked providers. */
export function SettingsPanel({account, panels, providers, providerError}: SettingsPanelProps) {
    const {newsletter, email, password, unlink, link, cancelEmail} = panels;
    const subscribed = account.newsletter === "subscribed";
    // A linked provider can be unlinked even if the server no longer offers it.
    const listed = [...new Set([...providers, ...account.providers])];
    return (
        <div className={PANEL}>
            <section className="flex flex-col gap-1.5">
                <h2 className={SECTION_TITLE}>Newsletter</h2>
                <p className="text-xs sm:text-sm">{NEWSLETTER_COPY[account.newsletter]}</p>
                {newsletter.isError && <FormError message={apiErrorMessage(newsletter.error)}/>}
                <button type="button" onClick={() => newsletter.mutate(!subscribed)} disabled={newsletter.isPending}
                        className={subscribed ? SECONDARY_BUTTON : PRIMARY_BUTTON}>
                    {newsletter.isPending ? "Saving…" : subscribed ? "Unsubscribe" : "Subscribe"}
                </button>
            </section>

            {listed.length > 0 && (
                <section className={SECTION}>
                    <h2 className={SECTION_TITLE}>Sign-in providers</h2>
                    {providerError && <FormError message={providerError}/>}
                    {unlink.isError && <FormError message={apiErrorMessage(unlink.error)}/>}
                    {link.mutation.isError && <FormError message={apiErrorMessage(link.mutation.error)}/>}
                    {account.hasPassword && listed.some((p) => !account.providers.includes(p)) && (
                        <Field label="Password, to link a login" type="password" name="link-password"
                               autoComplete="current-password" required={false} value={link.password}
                               onChange={link.setPassword} invalid={link.mutation.isError}/>
                    )}
                    {listed.map((provider) => {
                        const label = PROVIDER_LABELS[provider];
                        return (
                            <div key={provider} className="flex items-center gap-2 text-xs sm:text-sm">
                                <ProviderIcon provider={provider}/>
                                <span className="flex-1">{label}</span>
                                {account.providers.includes(provider) ? (
                                    <button type="button" onClick={() => unlink.mutate(provider)}
                                            disabled={unlink.isPending} aria-label={`Unlink ${label}`}
                                            className={SECONDARY_BUTTON}>
                                        Unlink
                                    </button>
                                ) : (
                                    <button type="button" onClick={() => link.start(provider)}
                                            disabled={link.mutation.isPending} aria-label={`Link ${label}`}
                                            className={SECONDARY_BUTTON}>
                                        Link
                                    </button>
                                )}
                            </div>
                        );
                    })}
                </section>
            )}

            <form onSubmit={password.onSubmit} className={SECTION}>
                <h2 className={SECTION_TITLE}>{account.hasPassword ? "Change password" : "Set a password"}</h2>
                {account.hasPassword && (
                    <Field label="Current password" type="password" name="current-password"
                           autoComplete="current-password" value={password.current} onChange={password.setCurrent}
                           invalid={password.mutation.isError}/>
                )}
                <Field label="New password" type="password" name="new-password" autoComplete="new-password"
                       value={password.next} onChange={password.setNext} invalid={password.mutation.isError}/>
                {password.mutation.isError && <FormError message={apiErrorMessage(password.mutation.error)}/>}
                {password.mutation.isSuccess &&
                    <FormNote message="Password saved. Your other browsers are signed out."/>}
                <button type="submit" disabled={password.mutation.isPending} className={PRIMARY_BUTTON}>
                    {password.mutation.isPending ? "Saving…" : "Save password"}
                </button>
            </form>

            <form onSubmit={email.onSubmit} className={SECTION}>
                <h2 className={SECTION_TITLE}>Change email address</h2>
                <p className="text-xs sm:text-sm break-words">Now: {account.email}</p>
                {account.pendingEmail && (
                    <>
                        <FormNote message={`Open the link we emailed to ${account.pendingEmail} to finish the change.`}/>
                        {cancelEmail.isError && <FormError message={apiErrorMessage(cancelEmail.error)}/>}
                        <button type="button" onClick={() => cancelEmail.mutate()} disabled={cancelEmail.isPending}
                                className={SECONDARY_BUTTON}>
                            Cancel the change
                        </button>
                    </>
                )}
                <Field label="New email address" type="email" name="new-email" autoComplete="email"
                       value={email.value} onChange={email.setValue} invalid={email.mutation.isError}/>
                {account.hasPassword && (
                    <Field label="Password" type="password" name="email-password" autoComplete="current-password"
                           value={email.password} onChange={email.setPassword} invalid={email.mutation.isError}/>
                )}
                {email.mutation.isError && <FormError message={apiErrorMessage(email.mutation.error)}/>}
                <button type="submit" disabled={email.mutation.isPending} className={PRIMARY_BUTTON}>
                    {email.mutation.isPending ? "Sending…" : "Email me a link"}
                </button>
            </form>
        </div>
    );
}
