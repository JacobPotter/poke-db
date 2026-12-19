import {FormEvent, useEffect, useState} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";
import {ArrowLeftIcon, UserCircleIcon} from "@heroicons/react/24/outline";
import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {
    useAccount,
    useDeleteAccount,
    useLogin,
    useLogout,
    useProviders,
    useRegister,
    useRequestPasswordReset,
    useSetNewsletter,
    useSetPassword
} from "@/query/hooks/useAccount.ts";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Result} from "../newsletter/Result.tsx";
import {LINK} from "../account/Field.tsx";
import {SignInForm} from "../account/SignInForm.tsx";
import {EmailLinkForm} from "../account/EmailLinkForm.tsx";
import {SetPasswordForm} from "../account/SetPasswordForm.tsx";
import {AccountDetails} from "../account/AccountDetails.tsx";
import {ProviderButtons} from "../account/ProviderButtons.tsx";
import {oauthErrorMessage} from "../account/providers.ts";
import {AccountMode} from "../account/types.ts";

function parseMode(raw: string | null): AccountMode {
    return raw === "register" || raw === "forgot" ? raw : "signin";
}

/**
 * AccountPage signs people up, in and out, resets passwords, and shows the
 * signed-in account. Google and GitHub sign-in returns here, with ?oauthError=
 * if it failed. Links from account emails land here with ?password=,
 * so mail scanners that only fetch URLs can't use them.
 *
 * The Pokédex remounts its screens when it swaps between the desktop and
 * mobile layouts, so the page owns every field and mutation.
 */
export function AccountPage() {
    const [searchParams] = useSearchParams();
    const navigate = useNavigate();
    const passwordToken = searchParams.get("password");
    const mode = parseMode(searchParams.get("mode"));
    const oauthError = searchParams.get("oauthError");

    const account = useAccount();
    // Without the list the form still works, just with no provider buttons.
    const providers = useProviders().data ?? [];
    const register = useRegister();
    const reset = useRequestPasswordReset();
    const login = useLogin();
    const logout = useLogout();
    const setPassword = useSetPassword();
    const newsletter = useSetNewsletter();
    const deleteAccount = useDeleteAccount();

    const [email, setEmail] = useState("");
    const [password, setPasswordField] = useState("");
    const [confirm, setConfirm] = useState("");
    const [mismatch, setMismatch] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [deleteConfirm, setDeleteConfirm] = useState("");

    // Signing out must not leave a typed password for the next person. The
    // "Account deleted" message stays.
    const signedOut = account.data === null;
    const {isError: deleteFailed, reset: resetDelete} = deleteAccount;
    useEffect(() => {
        if (!signedOut) return;
        setDeleting(false);
        setDeleteConfirm("");
        if (deleteFailed) resetDelete();
    }, [signedOut, deleteFailed, resetDelete]);

    const submit = (fn: () => void) => (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        fn();
    };

    const onSignIn = submit(() => {
        if (login.isPending) return;
        login.mutate({email: email.trim(), password}, {
            onSuccess: () => {
                setPasswordField("");
                // Drop an old ?oauthError=, or it would be back after signing out.
                navigate("/account", {replace: true});
            },
        });
    });
    const onRegister = submit(() => {
        if (!register.isPending) register.mutate(email.trim());
    });
    const onForgot = submit(() => {
        if (!reset.isPending) reset.mutate(email.trim());
    });
    const onSetPassword = submit(() => {
        if (setPassword.isPending || !passwordToken) return;
        if (password !== confirm) {
            setMismatch(true);
            return;
        }
        setMismatch(false);
        setPassword.mutate({token: passwordToken, password}, {
            onSuccess: () => {
                setPasswordField("");
                setConfirm("");
                // Drop the used token from the address bar and history.
                navigate("/account", {replace: true});
            },
        });
    });
    const onDelete = submit(() => {
        if (deleteAccount.isPending) return;
        deleteAccount.mutate(
            account.data?.hasPassword ? {password: deleteConfirm} : {email: deleteConfirm.trim()},
            {onSuccess: () => setDeleteConfirm("")},
        );
    });

    let screen;
    if (passwordToken) {
        screen = <SetPasswordForm password={password} confirm={confirm} onPasswordChange={setPasswordField}
                                  onConfirmChange={setConfirm} onSubmit={onSetPassword} mismatch={mismatch}
                                  mutation={setPassword}/>;
    } else if (deleteAccount.isSuccess) {
        screen = (
            <Result ok title="Account deleted" message={deleteAccount.data.message}>
                <button type="button" onClick={resetDelete} className={`${LINK} text-xs`}>Back to sign in</button>
            </Result>
        );
    } else if (account.isPending) {
        screen = (
            <div role="status" className="flex items-center justify-center h-full font-mono text-slate-900 dark:text-sky-50 text-sm animate-pulse">
                Loading your account…
            </div>
        );
    } else if (account.isError) {
        screen = <Result title="Couldn't load your account" message={apiErrorMessage(account.error)}/>;
    } else if (account.data && mode !== "forgot") {
        screen = <AccountDetails
            account={account.data}
            newsletter={newsletter}
            logout={logout}
            onToggleNewsletter={() => newsletter.mutate(account.data?.newsletter !== "subscribed")}
            onLogout={() => logout.mutate()}
            deleting={deleting}
            onStartDelete={() => setDeleting(true)}
            onCancelDelete={() => {
                setDeleting(false);
                setDeleteConfirm("");
                deleteAccount.reset();
            }}
            deleteConfirm={deleteConfirm}
            onDeleteConfirmChange={setDeleteConfirm}
            onDelete={onDelete}
            deleteMutation={deleteAccount}
        />;
    } else if (mode === "register") {
        screen = <EmailLinkForm title="Create an account" button="Email me a link" email={email}
                                note="We'll email you a link to choose your password. That proves the address is yours."
                                onEmailChange={setEmail} onSubmit={onRegister} mutation={register}>
            <ProviderButtons providers={providers}/>
        </EmailLinkForm>;
    } else if (mode === "forgot") {
        screen = <EmailLinkForm title="Reset your password" button="Email me a reset link" email={email}
                                note="If the address has an account, we'll email it a link to choose a new password."
                                onEmailChange={setEmail} onSubmit={onForgot} mutation={reset}/>;
    } else {
        screen = <SignInForm email={email} password={password} onEmailChange={setEmail}
                             onPasswordChange={setPasswordField} onSubmit={onSignIn} mutation={login}
                             providers={providers}
                             providerError={oauthError ? oauthErrorMessage(oauthError) : undefined}/>;
    }

    return (
        <Pokedex>
            <Pokedex.LeftScreen label="About accounts">
                <About/>
            </Pokedex.LeftScreen>
            <Pokedex.LeftControls statusText={account.data ? "ONLINE" : "GUEST"} statusLabel="Trainer"/>
            <Pokedex.RightScreen label="Your account" size={"large"}>
                {screen}
            </Pokedex.RightScreen>
            <Pokedex.KeyboardButtons size={"small"}>
                <div className="flex items-center justify-between w-full gap-2">
                    <Pokedex.DualPillVents className="hidden sm:flex short:hidden flex-shrink-0"/>
                    <Pokedex.KeyboardButton
                        prefixIcon={<ArrowLeftIcon className="w-4 h-4"/>}
                        variant="silver"
                        className="flex-1"
                        onClick={() => navigate("/pokemon/stats")}
                    >
                        Back to Pokédex
                    </Pokedex.KeyboardButton>
                </div>
            </Pokedex.KeyboardButtons>
        </Pokedex>
    );
}

function About() {
    return (
        <div className="flex flex-col gap-2 sm:gap-3 font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2">
            <h1 className="text-lg sm:text-xl font-bold flex items-center gap-2 border-b border-sky-600/50 pb-1.5">
                <UserCircleIcon className="w-5 h-5 text-amber-800 dark:text-amber-400 shrink-0"/>
                <span>Trainer account</span>
            </h1>
            <p className="text-xs sm:text-sm leading-relaxed">
                A PokeDB account lets you manage your Pokémon of the Week subscription in one place.
            </p>
            <ul className="text-xs sm:text-sm leading-relaxed list-disc pl-5 space-y-1 text-slate-900 dark:text-sky-100">
                <li>Subscribe or unsubscribe with one click</li>
                <li>Already subscribed? Sign up with the same address and the account picks it up</li>
                <li>Delete your account and its data at any time</li>
            </ul>
            <p className="text-xs text-sky-800 dark:text-sky-200/80 leading-relaxed">
                More is on the way: favorites, saved teams and more will live in your account.
            </p>
        </div>
    );
}
