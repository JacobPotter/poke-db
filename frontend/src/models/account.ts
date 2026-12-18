/** NewsletterState is an account's newsletter subscription. */
export type NewsletterState = "none" | "pending" | "subscribed" | "unsubscribed";

/** Account is the signed-in account, as GET /api/v1/account returns it. */
export interface Account {
    email: string;
    createdAt: string;
    newsletter: NewsletterState;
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

export interface DeleteAccountRequest {
    password: string;
}

export interface NewsletterPreferenceRequest {
    subscribed: boolean;
}
