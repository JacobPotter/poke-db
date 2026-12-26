import axios, {isAxiosError} from "axios";
import {MessageResponse} from "@/models/newsletter.ts";
import {
    Account,
    ChangeEmailRequest,
    ChangePasswordRequest,
    DeleteAccountRequest,
    EmailRequest,
    LinkProviderRequest,
    LoginRequest,
    NewsletterPreferenceRequest,
    ProfileRequest,
    ProviderName,
    ProvidersResponse,
    SetPasswordRequest
} from "@/models/account.ts";
import {signedInHint} from "@/query/signedInHint.ts";

const BASE = "/api/v1/account";

/** getAccount returns the signed-in account, or null when nobody is signed in. */
export async function getAccount(): Promise<Account | null> {
    try {
        const {data} = await axios.get<Account>(BASE);
        signedInHint.set(true);
        return data;
    } catch (error) {
        if (isAxiosError(error) && error.response?.status === 401) {
            signedInHint.set(false);
            return null;
        }
        throw error;
    }
}

/** getProviders returns the sign-in providers the server has configured. */
export async function getProviders() {
    const {data} = await axios.get<ProvidersResponse>(`${BASE}/providers`);
    return data.providers;
}

export async function register(email: string) {
    const body: EmailRequest = {email};
    const {data} = await axios.post<MessageResponse>(`${BASE}/register`, body);
    return data;
}

export async function requestPasswordReset(email: string) {
    const body: EmailRequest = {email};
    const {data} = await axios.post<MessageResponse>(`${BASE}/password-reset`, body);
    return data;
}

export async function setPassword(body: SetPasswordRequest) {
    const {data} = await axios.post<Account>(`${BASE}/password`, body);
    return data;
}

export async function login(body: LoginRequest) {
    const {data} = await axios.post<Account>(`${BASE}/login`, body);
    return data;
}

export async function logout() {
    // Writes need a JSON body, even an empty one.
    const {data} = await axios.post<MessageResponse>(`${BASE}/logout`, {});
    return data;
}

export async function setNewsletter(subscribed: boolean) {
    const body: NewsletterPreferenceRequest = {subscribed};
    const {data} = await axios.put<Account>(`${BASE}/newsletter`, body);
    return data;
}

export async function setProfile(body: ProfileRequest) {
    const {data} = await axios.put<Account>(`${BASE}/profile`, body);
    return data;
}

export async function changePassword(body: ChangePasswordRequest) {
    const {data} = await axios.put<Account>(`${BASE}/password`, body);
    return data;
}

/** changeEmail emails a link to the new address; the old one stays until it is used. */
export async function changeEmail(body: ChangeEmailRequest) {
    const {data} = await axios.post<Account>(`${BASE}/email`, body);
    return data;
}

export async function confirmEmail(token: string) {
    const {data} = await axios.post<MessageResponse>(`${BASE}/email/confirm`, {token});
    return data;
}

export async function cancelEmailChange() {
    const {data} = await axios.delete<Account>(`${BASE}/email`, {data: {}});
    return data;
}

/** linkProvider returns the address to open to link a provider. */
export async function linkProvider({provider, password}: LinkProviderRequest) {
    const {data} = await axios.post<{ url: string }>(`${BASE}/identities/${provider}`, {password});
    return data;
}

export async function unlinkProvider(provider: ProviderName) {
    const {data} = await axios.delete<Account>(`${BASE}/identities/${provider}`, {data: {}});
    return data;
}

export async function deleteAccount(body: DeleteAccountRequest) {
    const {data} = await axios.delete<MessageResponse>(BASE, {data: body});
    return data;
}
