import {isAxiosError} from "axios";
import {MessageResponse} from "@/models/newsletter.ts";

const FALLBACK_ERROR = "Something went wrong. Try again later.";

/** The API's own message for a failed request, or a generic one. */
export function apiErrorMessage(error: unknown): string {
    if (isAxiosError<MessageResponse>(error)) {
        const message = error.response?.data?.message;
        if (typeof message === "string" && message.trim() !== "") {
            return message;
        }
    }
    return FALLBACK_ERROR;
}
