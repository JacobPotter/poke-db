import {FormEvent} from "react";
import {UseMutationResult} from "@tanstack/react-query";
import {MessageResponse} from "@/models/newsletter.ts";

/** AccountMode is which signed-out form the account page shows. */
export type AccountMode = "signin" | "register" | "forgot";

/** EmailMutation sends an email address and answers with a message. */
export type EmailMutation = UseMutationResult<MessageResponse, Error, string>;

export type SubmitHandler = (e: FormEvent<HTMLFormElement>) => void;
