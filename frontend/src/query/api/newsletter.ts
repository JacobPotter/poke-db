import axios, {isAxiosError} from "axios";
import {MessageResponse, NewsletterTokenRequest, SubscribeRequest} from "@/models/newsletter.ts";

export async function subscribeToNewsletter(email: string) {
    const body: SubscribeRequest = {email};
    const {data} = await axios.post<MessageResponse>("/api/v1/newsletter/subscribe", body);
    return data;
}

export async function confirmNewsletter(token: string) {
    const body: NewsletterTokenRequest = {token};
    const {data} = await axios.post<MessageResponse>("/api/v1/newsletter/confirm", body);
    return data;
}

export async function unsubscribeFromNewsletter(token: string) {
    const body: NewsletterTokenRequest = {token};
    const {data} = await axios.post<MessageResponse>("/api/v1/newsletter/unsubscribe", body);
    return data;
}

const FALLBACK_ERROR = "Something went wrong. Try again later.";

/** The API's own message for a failed newsletter request, or a generic one. */
export function newsletterErrorMessage(error: unknown): string {
    if (isAxiosError<MessageResponse>(error)) {
        const message = error.response?.data?.message;
        if (typeof message === "string" && message.trim() !== "") {
            return message;
        }
    }
    return FALLBACK_ERROR;
}
