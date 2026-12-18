import {useEffect} from "react";

/**
 * useTokenAction runs an action once with the token from an emailed link.
 *
 * It starts on the next tick, so the mount that StrictMode throws away in
 * development cancels it. Sending it from that mount would lose the result:
 * TanStack Query detaches a mutation from a component that unmounts.
 */
export function useTokenAction(token: string | null, run: (token: string) => void) {
    useEffect(() => {
        if (!token) return;
        const timer = setTimeout(() => run(token));
        return () => clearTimeout(timer);
    }, [token, run]);
}
