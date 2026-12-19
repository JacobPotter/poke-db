import {ProviderName} from "@/models/account.ts";
import {SECONDARY_BUTTON} from "./Field.tsx";
import {ProviderIcon} from "./ProviderIcon.tsx";
import {PROVIDER_LABELS} from "./providers.ts";

/**
 * ProviderButtons offer Google and GitHub sign-in, whichever the server has
 * configured. They are plain links: the API redirects the whole page to the
 * provider and back.
 */
export function ProviderButtons({providers}: { providers: ProviderName[] }) {
    if (providers.length === 0) return null;
    return (
        <div className="flex flex-col gap-2">
            <p className="flex items-center gap-2 text-xs text-sky-800 dark:text-sky-200/80 before:flex-1 before:border-t before:border-sky-600/50 after:flex-1 after:border-t after:border-sky-600/50">
                or
            </p>
            {providers.map((provider) => (
                <a key={provider} href={`/api/v1/account/oauth/${provider}/start`}
                   className={`${SECONDARY_BUTTON} flex items-center justify-center gap-2`}>
                    <ProviderIcon provider={provider}/>
                    Continue with {PROVIDER_LABELS[provider]}
                </a>
            ))}
        </div>
    );
}
