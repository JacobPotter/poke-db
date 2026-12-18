import axios, {isAxiosError} from "axios";
import {MessageResponse} from "@/models/newsletter.ts";
import {
    Account,
    DeleteAccountRequest,
    EmailRequest,
    LoginRequest,
    NewsletterPreferenceRequest,
    SetPasswordRequest
} from "@/models/account.ts";

const BASE = "/api/v1/account";

/** getAccount returns the signed-in account, or null when nobody is signed in. */
export async function getAccount(): Promise<Account | null> {
    try {
        const {data} = await axios.get<Account>(BASE);
        return data;
    } catch (error) {
        if (isAxiosError(error) && error.response?.status === 401) {
            return null;
        }
        throw error;
    }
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

export async function deleteAccount(password: string) {
    const body: DeleteAccountRequest = {password};
    const {data} = await axios.delete<MessageResponse>(BASE, {data: body});
    return data;
}
