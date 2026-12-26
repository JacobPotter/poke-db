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
    /** A new address that hasn't been confirmed yet. */
    pendingEmail?: string;
    displayName: string;
    avatar: ProfilePokemon | null;
    favorite: ProfilePokemon | null;
}

/** ProfilePokemon is a species chosen on a profile. */
export interface ProfilePokemon {
    id: number;
    name: string;
    spriteUrl: string;
}

/** ProfileRequest replaces the whole profile; null clears a Pokémon. */
export interface ProfileRequest {
    displayName: string;
    avatarSpeciesId: number | null;
    favoriteSpeciesId: number | null;
}

/** The passwords below are left out for an account that has none. */
export interface ChangePasswordRequest {
    currentPassword?: string;
    newPassword: string;
}

export interface ChangeEmailRequest {
    email: string;
    password?: string;
}

/** The password is left out for an account that has none. */
export interface LinkProviderRequest {
    provider: ProviderName;
    password?: string;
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
