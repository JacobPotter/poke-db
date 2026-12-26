import {FormEvent, useState} from "react";
import {Link, useNavigate, useSearchParams} from "react-router-dom";
import {ArrowLeftIcon, UserCircleIcon} from "@heroicons/react/24/outline";
import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {
    useAccount,
    useConfirmEmail,
    useLogin,
    useProviders,
    useRegister,
    useRequestPasswordReset,
    useSetPassword
} from "@/query/hooks/useAccount.ts";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Result} from "../newsletter/Result.tsx";
import {LINK} from "../account/Field.tsx";
import {SignInForm} from "../account/SignInForm.tsx";
import {EmailLinkForm} from "../account/EmailLinkForm.tsx";
import {SetPasswordForm} from "../account/SetPasswordForm.tsx";
import {ProfilePanel} from "../account/ProfilePanel.tsx";
import {SettingsPanel} from "../account/SettingsPanel.tsx";
import {DataPanel} from "../account/DataPanel.tsx";
import {useAccountPanels} from "../account/useAccountPanels.ts";
import {ProviderButtons} from "../account/ProviderButtons.tsx";
import {oauthErrorMessage} from "../account/providers.ts";
import {useTokenAction} from "@/hooks/useTokenAction.ts";
import {AccountMode, AccountTab} from "../account/types.ts";

function parseMode(raw: string | null): AccountMode {
    return raw === "register" || raw === "forgot" ? raw : "signin";
}

function parseTab(raw: string | null): AccountTab {
    return raw === "settings" || raw === "data" ? raw : "profile";
}

/**
 * AccountPage signs people up, in and out, resets passwords, and shows the
 * signed-in account. Google and GitHub sign-in returns here, with ?oauthError=
 * if it failed. Links from account emails land here with ?password= or
 * ?email= (a new address), so mail scanners that only fetch URLs can't use them.
 * A new address is only confirmed while signed in to the account that asked.
 *
 * The Pokédex remounts its screens when it swaps between the desktop and
 * mobile layouts, so the page owns every field and mutation.
 */
export function AccountPage() {
    const [searchParams, setSearchParams] = useSearchParams();
    const navigate = useNavigate();
    const passwordToken = searchParams.get("password");
    const mode = parseMode(searchParams.get("mode"));
    const emailToken = searchParams.get("email");
    const tab = parseTab(searchParams.get("tab"));
    const oauthError = searchParams.get("oauthError");
    const providerError = oauthError ? oauthErrorMessage(oauthError) : undefined;

    const account = useAccount();
    // Without the list the form still works, just with no provider buttons.
    const providers = useProviders().data ?? [];
    const register = useRegister();
    const reset = useRequestPasswordReset();
    const login = useLogin();
    const setPassword = useSetPassword();
    const confirmEmail = useConfirmEmail();
    const panels = useAccountPanels(account.data);
    const {mutation: deleteAccount} = panels.deletion;

    const [email, setEmail] = useState("");
    const [password, setPasswordField] = useState("");
    const [confirm, setConfirm] = useState("");
    const [mismatch, setMismatch] = useState(false);

    useTokenAction(account.data ? emailToken : null, confirmEmail.mutate);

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
                // A new-address link stays, to be confirmed now.
                if (!emailToken) navigate("/account", {replace: true});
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
    const showTab = (next: AccountTab) => setSearchParams(next === "profile" ? {} : {tab: next});

    let screen;
    let showTabs = false;
    if (passwordToken) {
        screen = <SetPasswordForm password={password} confirm={confirm} onPasswordChange={setPasswordField}
                                  onConfirmChange={setConfirm} onSubmit={onSetPassword} mismatch={mismatch}
                                  mutation={setPassword}/>;
    } else if (emailToken && (account.data || confirmEmail.isSuccess || confirmEmail.isError)) {
        const toAccount = <Link to="/account" className={LINK}>Go to your account</Link>;
        if (confirmEmail.isSuccess) {
            screen = <Result ok title="Address changed" message={confirmEmail.data.message}>{toAccount}</Result>;
        } else if (confirmEmail.isError) {
            screen = <Result title="Couldn't change your address"
                             message={apiErrorMessage(confirmEmail.error)}>{toAccount}</Result>;
        } else {
            screen = <Working message="Changing your address…"/>;
        }
    } else if (deleteAccount.isSuccess) {
        screen = (
            <Result ok title="Account deleted" message={deleteAccount.data.message}>
                <button type="button" onClick={deleteAccount.reset} className={`${LINK} text-xs`}>Back to sign in</button>
            </Result>
        );
    } else if (account.isPending) {
        screen = <Working message="Loading your account…"/>;
    } else if (account.isError) {
        screen = <Result title="Couldn't load your account" message={apiErrorMessage(account.error)}/>;
    } else if (account.data && mode !== "forgot" && !emailToken) {
        showTabs = true;
        if (tab === "settings") {
            screen = <SettingsPanel account={account.data} panels={panels} providers={providers}
                                    providerError={providerError}/>;
        } else if (tab === "data") {
            screen = <DataPanel account={account.data} panels={panels}/>;
        } else {
            screen = <ProfilePanel account={account.data} panels={panels}/>;
        }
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
                             providerError={providerError}
                             note={emailToken ? "Sign in to finish changing your address. If you use Google or GitHub, open the link again afterwards." : undefined}/>;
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
            {showTabs && (
                <Pokedex.TabButtons layout="thirds">
                    <Pokedex.TabButton labelOnDesktop type="profile" label="Profile" shortLabel="Profile" pulse={tab === "profile"}
                                       onClick={() => showTab("profile")}/>
                    <Pokedex.TabButton labelOnDesktop type="settings" label="Settings" shortLabel="Settings" pulse={tab === "settings"}
                                       onClick={() => showTab("settings")}/>
                    <Pokedex.TabButton labelOnDesktop type="data" label="Your data" shortLabel="Data" pulse={tab === "data"}
                                       onClick={() => showTab("data")}/>
                </Pokedex.TabButtons>
            )}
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

function Working({message}: { message: string }) {
    return (
        <div role="status"
             className="flex items-center justify-center h-full font-mono text-slate-900 dark:text-sky-50 text-sm animate-pulse">
            {message}
        </div>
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
                A PokeDB account keeps your trainer profile and your Pokémon of the Week subscription in one place.
            </p>
            <ul className="text-xs sm:text-sm leading-relaxed list-disc pl-5 space-y-1 text-slate-900 dark:text-sky-100">
                <li>Pick an avatar and your favorite Pokémon</li>
                <li>Subscribe or unsubscribe with one click</li>
                <li>Already subscribed? Sign up with the same address and the account picks it up</li>
                <li>Download your data or delete your account at any time</li>
            </ul>
            <p className="text-xs text-sky-800 dark:text-sky-200/80 leading-relaxed">
                More is on the way: saved teams and more will live in your account.
            </p>
        </div>
    );
}
