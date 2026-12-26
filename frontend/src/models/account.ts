/** NewsletterState is an account's newsletter subscription. */
export type NewsletterState = "none" | "pending" | "subscribed" | "unsubscribed";

/** ProviderName is a sign-in provider the site supports. */
export type ProviderName = "google" | "github";

/** Account is the signed-in account, as GET /api/v1/account returns it. */
export interface Account {
    email: string;
    createdAt: string;
    newsletter: NewsletterState;
    /** False for accounts that only sign in with a provider. */
    hasPassword: boolean;
    /** The linked sign-in providers. */
    providers: ProviderName[];
}

export interface EmailRequest {
    email: string;
}

export interface LoginRequest {
    email: string;
    password: string;
}

export interface SetPasswordRequest {
    token: string;
    password: string;
}

export interface ProvidersResponse {
    providers: ProviderName[];
}

/** Confirms deletion: the password, or the email address of an account without one. */
export type DeleteAccountRequest = { password: string } | { email: string };

export interface NewsletterPreferenceRequest {
    subscribed: boolean;
}
