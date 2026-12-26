import {FormEvent, useEffect, useState} from "react";
import {Account, ProfilePokemon, ProviderName} from "@/models/account.ts";
import {
    useCancelEmailChange,
    useChangeEmail,
    useChangePassword,
    useDeleteAccount,
    useLinkProvider,
    useLogout,
    useSetNewsletter,
    useSetProfile,
    useUnlinkProvider
} from "@/query/hooks/useAccount.ts";

/** PokemonSlot is a Pokémon a profile can choose. */
export type PokemonSlot = "avatar" | "favorite";

interface ProfileDraft {
    displayName: string;
    avatar: ProfilePokemon | null;
    favorite: ProfilePokemon | null;
}

/**
 * useAccountPanels holds the fields and mutations of the signed-in account's
 * tabs. The page calls it, so switching tabs or Pokédex layouts doesn't lose
 * what someone has typed.
 */
export function useAccountPanels(account: Account | null | undefined) {
    const logout = useLogout();
    const newsletter = useSetNewsletter();
    const saveProfile = useSetProfile();
    const changePassword = useChangePassword();
    const changeEmail = useChangeEmail();
    const cancelEmail = useCancelEmailChange();
    const linkProvider = useLinkProvider();
    const unlink = useUnlinkProvider();
    const deleteAccount = useDeleteAccount();

    // null until something is edited, so the form follows the saved profile.
    const [draft, setDraft] = useState<ProfileDraft | null>(null);
    const [picking, setPicking] = useState<PokemonSlot | null>(null);
    const [search, setSearch] = useState("");
    const [currentPassword, setCurrentPassword] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [newEmail, setNewEmail] = useState("");
    const [emailPassword, setEmailPassword] = useState("");
    const [linkPassword, setLinkPassword] = useState("");
    const [deleting, setDeleting] = useState(false);
    const [deleteConfirm, setDeleteConfirm] = useState("");

    // Signing out must not leave one person's edits or passwords for the next.
    const signedOut = account === null;
    const {reset: resetProfile} = saveProfile;
    const {reset: resetPassword} = changePassword;
    const {reset: resetEmail} = changeEmail;
    const {reset: resetCancelEmail} = cancelEmail;
    const {reset: resetLink} = linkProvider;
    const {reset: resetUnlink} = unlink;
    const {reset: resetNewsletter} = newsletter;
    // A finished deletion keeps its message.
    const {isError: deleteFailed, reset: resetDelete} = deleteAccount;
    useEffect(() => {
        if (!signedOut) return;
        setDraft(null);
        setPicking(null);
        setSearch("");
        setCurrentPassword("");
        setNewPassword("");
        setNewEmail("");
        setEmailPassword("");
        setDeleting(false);
        setDeleteConfirm("");
        setLinkPassword("");
        resetProfile();
        resetPassword();
        resetEmail();
        resetCancelEmail();
        resetLink();
        resetUnlink();
        resetNewsletter();
        if (deleteFailed) resetDelete();
    }, [signedOut, resetProfile, resetPassword, resetEmail, resetCancelEmail, resetLink, resetUnlink, resetNewsletter,
        deleteFailed, resetDelete]);

    const submit = (pending: boolean, send: () => void) => (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (!pending) send();
    };
    const saved: ProfileDraft = {
        displayName: account?.displayName ?? "",
        avatar: account?.avatar ?? null,
        favorite: account?.favorite ?? null,
    };
    const profile = draft ?? saved;
    const edit = (change: Partial<ProfileDraft>) => {
        saveProfile.reset();
        setDraft({...profile, ...change});
    };
    const closePicker = () => {
        setPicking(null);
        setSearch("");
    };

    return {
        logout,
        newsletter,
        unlink,
        cancelEmail,
        link: {
            password: linkPassword,
            setPassword: setLinkPassword,
            mutation: linkProvider,
            start: (provider: ProviderName) => {
                if (linkProvider.isPending) return;
                linkProvider.mutate({provider, password: account?.hasPassword ? linkPassword : undefined});
            },
        },
        profile: {
            ...profile,
            dirty: draft !== null,
            mutation: saveProfile,
            setDisplayName: (displayName: string) => edit({displayName}),
            picking,
            search,
            setSearch,
            openPicker: (slot: PokemonSlot) => {
                setSearch("");
                setPicking(slot);
            },
            closePicker,
            choose: (slot: PokemonSlot, pokemon: ProfilePokemon | null) => {
                edit({[slot]: pokemon});
                closePicker();
            },
            onSubmit: submit(saveProfile.isPending, () => saveProfile.mutate({
                displayName: profile.displayName.trim(),
                avatarSpeciesId: profile.avatar?.id ?? null,
                favoriteSpeciesId: profile.favorite?.id ?? null,
            }, {onSuccess: () => setDraft(null)})),
        },
        password: {
            current: currentPassword,
            setCurrent: setCurrentPassword,
            next: newPassword,
            setNext: setNewPassword,
            mutation: changePassword,
            onSubmit: submit(changePassword.isPending, () => changePassword.mutate({
                currentPassword: account?.hasPassword ? currentPassword : undefined,
                newPassword,
            }, {
                onSuccess: () => {
                    setCurrentPassword("");
                    setNewPassword("");
                },
            })),
        },
        email: {
            value: newEmail,
            setValue: setNewEmail,
            password: emailPassword,
            setPassword: setEmailPassword,
            mutation: changeEmail,
            onSubmit: submit(changeEmail.isPending, () => changeEmail.mutate({
                email: newEmail.trim(),
                password: account?.hasPassword ? emailPassword : undefined,
            }, {
                onSuccess: () => {
                    setNewEmail("");
                    setEmailPassword("");
                },
            })),
        },
        deletion: {
            open: deleting,
            start: () => setDeleting(true),
            cancel: () => {
                setDeleting(false);
                setDeleteConfirm("");
                deleteAccount.reset();
            },
            confirm: deleteConfirm,
            setConfirm: setDeleteConfirm,
            mutation: deleteAccount,
            onSubmit: submit(deleteAccount.isPending, () => deleteAccount.mutate(
                account?.hasPassword ? {password: deleteConfirm} : {email: deleteConfirm.trim()},
                {onSuccess: () => setDeleteConfirm("")},
            )),
        },
    };
}

export type AccountPanels = ReturnType<typeof useAccountPanels>;
