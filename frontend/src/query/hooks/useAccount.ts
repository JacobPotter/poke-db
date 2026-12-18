import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query";
import {
    changeEmail,
    changePassword,
    confirmEmail,
    deleteAccount,
    login,
    logout,
    register,
    requestPasswordReset,
    setNewsletter,
    setPassword,
    setProfile,
    unlinkProvider
} from "@/query/api/account.ts";
import {ACCOUNT_PROVIDERS_QUERY_OPTIONS, ACCOUNT_QUERY_OPTIONS} from "@/query/keyFactories.ts";
import {signedInHint} from "@/query/signedInHint.ts";
import {Account} from "@/models/account.ts";

/** useAccount is the signed-in account, or null when nobody is signed in. */
export const useAccount = () => useQuery(ACCOUNT_QUERY_OPTIONS);

/**
 * useKnownAccount is the account for the Pokédex header, which is on every
 * page. It only asks the API if this browser has been signed in before.
 */
export const useKnownAccount = () =>
    useQuery({...ACCOUNT_QUERY_OPTIONS, enabled: signedInHint.get(), staleTime: 10 * 60 * 1000});

/** useProviders is the sign-in providers the server has configured. */
export const useProviders = () => useQuery(ACCOUNT_PROVIDERS_QUERY_OPTIONS);

/** Mutations that answer with the account store it as the signed-in account. */
function useSetsAccount() {
    const client = useQueryClient();
    return (account: Account | null) => {
        signedInHint.set(account !== null);
        client.setQueryData(ACCOUNT_QUERY_OPTIONS.queryKey, account);
    };
}

export const useRegister = () => useMutation({mutationFn: register});

export const useRequestPasswordReset = () => useMutation({mutationFn: requestPasswordReset});

export const useSetPassword = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: setPassword, onSuccess: setAccount});
};

export const useLogin = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: login, onSuccess: setAccount});
};

export const useLogout = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: logout, onSuccess: () => setAccount(null)});
};

export const useSetNewsletter = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: setNewsletter, onSuccess: setAccount});
};

export const useDeleteAccount = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: deleteAccount, onSuccess: () => setAccount(null)});
};

export const useSetProfile = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: setProfile, onSuccess: setAccount});
};

export const useChangePassword = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: changePassword, onSuccess: setAccount});
};

export const useChangeEmail = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: changeEmail, onSuccess: setAccount});
};

export const useConfirmEmail = () => {
    const client = useQueryClient();
    return useMutation({
        mutationFn: confirmEmail,
        onSuccess: () => client.invalidateQueries({queryKey: ACCOUNT_QUERY_OPTIONS.queryKey}),
    });
};

export const useUnlinkProvider = () => {
    const setAccount = useSetsAccount();
    return useMutation({mutationFn: unlinkProvider, onSuccess: setAccount});
};
