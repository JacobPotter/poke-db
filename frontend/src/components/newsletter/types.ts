import {UseMutationResult} from "@tanstack/react-query";
import {MessageResponse} from "@/models/newsletter.ts";

/** TokenAction is what a link from a newsletter email asks the page to do. */
export type TokenAction = "confirm" | "unsubscribe";

/** NewsletterMutation is a newsletter request that takes one string (an email or a token). */
export type NewsletterMutation = UseMutationResult<MessageResponse, Error, string>;
