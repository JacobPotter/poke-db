import axios from "axios";
import {apiErrorMessage} from "@/query/api/errors.ts";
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

/** The API's own message for a failed newsletter request, or a generic one. */
export const newsletterErrorMessage = apiErrorMessage;
