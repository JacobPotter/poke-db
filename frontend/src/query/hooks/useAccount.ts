import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query";
import {
    deleteAccount,
    login,
    logout,
    register,
    requestPasswordReset,
    setNewsletter,
    setPassword
} from "@/query/api/account.ts";
import {ACCOUNT_PROVIDERS_QUERY_OPTIONS, ACCOUNT_QUERY_OPTIONS} from "@/query/keyFactories.ts";
import {Account} from "@/models/account.ts";

/** useAccount is the signed-in account, or null when nobody is signed in. */
export const useAccount = () => useQuery(ACCOUNT_QUERY_OPTIONS);

/** useProviders is the sign-in providers the server has configured. */
export const useProviders = () => useQuery(ACCOUNT_PROVIDERS_QUERY_OPTIONS);

/** Mutations that answer with the account store it as the signed-in account. */
function useSetsAccount() {
    const client = useQueryClient();
    return (account: Account | null) => client.setQueryData(ACCOUNT_QUERY_OPTIONS.queryKey, account);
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
