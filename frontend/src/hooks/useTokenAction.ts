import {useEffect, useRef} from "react";

/**
 * useTokenAction runs an action once with the token from an emailed link.
 * Coming back to the link, say with the Back button, doesn't send it again.
 *
 * It starts on the next tick, so the mount that StrictMode throws away in
 * development cancels it. Sending it from that mount would lose the result:
 * TanStack Query detaches a mutation from a component that unmounts.
 */
export function useTokenAction(token: string | null, run: (token: string) => void) {
    const sent = useRef<string | null>(null);
    useEffect(() => {
        if (!token || sent.current === token) return;
        const timer = setTimeout(() => {
            sent.current = token;
            run(token);
        });
        return () => clearTimeout(timer);
    }, [token, run]);
}
