import {ProviderName} from "@/models/account.ts";

export const PROVIDER_LABELS: Record<ProviderName, string> = {google: "Google", github: "GitHub"};

const OAUTH_ERRORS: Record<string, string> = {
    cancelled: "You cancelled the sign-in.",
    expired: "That sign-in took too long or started in another browser. Try again.",
    unverified: "That account has no verified email address. Verify it with the provider, or sign up with your email.",
    exists: "Your email address already has a PokeDB account. Sign in the way you usually do, then link this login under Settings.",
    unavailable: "That way to sign in isn't available right now.",
    taken: "That login already belongs to another PokeDB account.",
    busy: "Too many sign-in attempts. Try again in a minute.",
};

/** oauthErrorMessage explains the ?oauthError= code the API redirects back with. */
export const oauthErrorMessage = (code: string): string =>
    OAUTH_ERRORS[code] ?? "That didn't work. Try again later.";
