import {Link} from "react-router-dom";
import {UseMutationResult} from "@tanstack/react-query";
import {isAxiosError} from "axios";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account, SetPasswordRequest} from "@/models/account.ts";
import {Field, FORM, FormError, LINK, PRIMARY_BUTTON} from "./Field.tsx";
import {SubmitHandler} from "./types.ts";

export const MIN_PASSWORD_LENGTH = 8;

export interface SetPasswordFormProps {
    password: string;
    confirm: string;
    onPasswordChange: (password: string) => void;
    onConfirmChange: (confirm: string) => void;
    onSubmit: SubmitHandler;
    /** mismatch is set when the two passwords differ on submit. */
    mismatch: boolean;
    mutation: UseMutationResult<Account, Error, SetPasswordRequest>;
}

/**
 * SetPasswordForm chooses a password from an emailed sign-up or reset link.
 * Setting it signs the browser in.
 */
export function SetPasswordForm(props: SetPasswordFormProps) {
    const {password, confirm, onPasswordChange, onConfirmChange, onSubmit, mismatch, mutation} = props;
    // A used or expired link can't be fixed by retyping the password.
    const status = isAxiosError(mutation.error) ? mutation.error.response?.status : undefined;
    const badLink = mutation.isError && (status === 410 || /link/i.test(apiErrorMessage(mutation.error)));
    return (
        <form onSubmit={onSubmit} className={FORM}>
            <h2 className="text-base sm:text-lg font-bold">Choose a password</h2>
            <Field label="New password" type="password" name="password" autoComplete="new-password"
                   value={password} onChange={onPasswordChange} invalid={mutation.isError || mismatch}/>
            <Field label="Repeat password" type="password" name="confirm" autoComplete="new-password"
                   value={confirm} onChange={onConfirmChange} invalid={mismatch}/>
            {mismatch && <FormError message="The passwords don't match."/>}
            {mutation.isError && !mismatch && <FormError message={apiErrorMessage(mutation.error)}/>}
            {badLink && (
                <p className="text-[11px] sm:text-xs">
                    <Link to="/account?mode=forgot" className={LINK}>Email me a new link</Link>
                </p>
            )}
            <button type="submit" disabled={mutation.isPending} className={PRIMARY_BUTTON}>
                {mutation.isPending ? "Saving…" : "Save password"}
            </button>
            <p className="text-[11px] sm:text-xs text-sky-200/80">
                Use at least {MIN_PASSWORD_LENGTH} characters. A few unrelated words make a strong password.
            </p>
        </form>
    );
}
