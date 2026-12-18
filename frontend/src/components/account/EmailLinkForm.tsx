import {ReactNode} from "react";
import {Link} from "react-router-dom";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Result} from "../newsletter/Result.tsx";
import {Field, FORM, FormError, LINK, PRIMARY_BUTTON} from "./Field.tsx";
import {EmailMutation, SubmitHandler} from "./types.ts";

export interface EmailLinkFormProps {
    title: string;
    button: string;
    note: string;
    email: string;
    onEmailChange: (email: string) => void;
    onSubmit: SubmitHandler;
    mutation: EmailMutation;
    /** Shown under the form. */
    children?: ReactNode;
}

/**
 * EmailLinkForm asks for an address and emails it a link: to finish signing
 * up, or to reset a forgotten password.
 */
export function EmailLinkForm(props: EmailLinkFormProps) {
    const {title, button, note, email, onEmailChange, onSubmit, mutation, children} = props;
    if (mutation.isSuccess) {
        return (
            <Result ok title="Check your inbox" message={mutation.data.message}>
                <button type="button" onClick={mutation.reset} className={`${LINK} text-xs`}>
                    Use a different address
                </button>
            </Result>
        );
    }
    return (
        <form onSubmit={onSubmit} className={FORM}>
            <h2 className="text-base sm:text-lg font-bold">{title}</h2>
            <Field label="Email address" type="email" name="email" autoComplete="email" value={email}
                   onChange={onEmailChange} invalid={mutation.isError} placeholder="trainer@example.com"/>
            {mutation.isError && <FormError message={apiErrorMessage(mutation.error)}/>}
            <button type="submit" disabled={mutation.isPending} className={PRIMARY_BUTTON}>
                {mutation.isPending ? "Sending…" : button}
            </button>
            <p className="text-xs text-sky-800 dark:text-sky-200/80">{note}</p>
            <p className="text-xs text-sky-800 dark:text-sky-200/80">
                Already have an account? <Link to="/account" className={LINK}>Sign in</Link>
            </p>
            {children}
        </form>
    );
}
