const KEY = "pokedb.signedIn";

/**
 * The session cookie is HttpOnly, so the page can't see whether someone is
 * signed in. This remembers that they were, so that visitors who never
 * signed in don't ask the API for an account on every page.
 */
export const signedInHint = {
    get(): boolean {
        try {
            return localStorage.getItem(KEY) === "1";
        } catch {
            return false; // Storage is blocked.
        }
    },
    set(signedIn: boolean) {
        try {
            if (signedIn) localStorage.setItem(KEY, "1");
            else localStorage.removeItem(KEY);
        } catch {
            // Storage is blocked; the header just shows no avatar.
        }
    },
};
