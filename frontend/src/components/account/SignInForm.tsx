import {Link} from "react-router-dom";
import {UseMutationResult} from "@tanstack/react-query";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account, LoginRequest, ProviderName} from "@/models/account.ts";
import {Field, FORM, FormError, FormNote, LINK, PRIMARY_BUTTON} from "./Field.tsx";
import {ProviderButtons} from "./ProviderButtons.tsx";
import {SubmitHandler} from "./types.ts";

export interface SignInFormProps {
    email: string;
    password: string;
    onEmailChange: (email: string) => void;
    onPasswordChange: (password: string) => void;
    onSubmit: SubmitHandler;
    mutation: UseMutationResult<Account, Error, LoginRequest>;
    providers: ProviderName[];
    /** Why a Google or GitHub sign-in just failed. */
    providerError?: string;
    /** Why signing in is needed here. */
    note?: string;
}

/** SignInForm signs in with an email and password, or with a provider. */
export function SignInForm(props: SignInFormProps) {
    const {email, password, onEmailChange, onPasswordChange, onSubmit, mutation, providers, providerError, note} = props;
    return (
        <form onSubmit={onSubmit} className={FORM}>
            <h2 className="text-base sm:text-lg font-bold">Sign in</h2>
            {note && <FormNote message={note}/>}
            {providerError && !mutation.isError && <FormError message={providerError}/>}
            <Field label="Email address" type="email" name="email" autoComplete="email" value={email}
                   onChange={onEmailChange} invalid={mutation.isError} placeholder="trainer@example.com"/>
            <Field label="Password" type="password" name="password" autoComplete="current-password"
                   value={password} onChange={onPasswordChange} invalid={mutation.isError}/>
            {mutation.isError && <FormError message={apiErrorMessage(mutation.error)}/>}
            <button type="submit" disabled={mutation.isPending} className={PRIMARY_BUTTON}>
                {mutation.isPending ? "Signing in…" : "Sign in"}
            </button>
            <p className="text-xs text-sky-800 dark:text-sky-200/80 flex flex-wrap gap-x-3 gap-y-1">
                <Link to="/account?mode=register" className={LINK}>Create an account</Link>
                <Link to="/account?mode=forgot" className={LINK}>Forgot your password?</Link>
            </p>
            <ProviderButtons providers={providers}/>
        </form>
    );
}
