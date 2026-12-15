export interface SubscribeRequest {
    email: string;
}

export interface NewsletterTokenRequest {
    token: string;
}

/** Every newsletter endpoint answers with a short message meant for the reader. */
export interface MessageResponse {
    message: string;
}
