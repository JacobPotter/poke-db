import {useCallback, useSyncExternalStore} from "react";
import {DESKTOP_MEDIA_QUERY} from "@/constants/layout.ts";

/** useMediaQuery reports whether a CSS media query matches, and re-renders when that changes. */
export function useMediaQuery(query: string): boolean {
    const subscribe = useCallback((onChange: () => void) => {
        if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
        const mediaQuery = window.matchMedia(query);
        mediaQuery.addEventListener("change", onChange);
        return () => mediaQuery.removeEventListener("change", onChange);
    }, [query]);

    const getSnapshot = () => typeof window !== "undefined" && !!window.matchMedia && window.matchMedia(query).matches;

    return useSyncExternalStore(subscribe, getSnapshot, () => false);
}

/** useIsDesktop reports whether the two-screen desktop Pokédex is in use (the `md` screen). */
export const useIsDesktop = () => useMediaQuery(DESKTOP_MEDIA_QUERY);
