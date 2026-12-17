import {PointerEvent, useCallback, useRef} from "react";

export interface SwipeHandlers {
    /** Called when the pointer moves left, e.g. to show the next item. */
    onSwipeLeft?: () => void;
    /** Called when the pointer moves right, e.g. to show the previous item. */
    onSwipeRight?: () => void;
}

/** Minimum horizontal travel, in CSS pixels, for a gesture to count as a swipe. */
export const SWIPE_THRESHOLD = 40;

/**
 * useSwipe turns horizontal pointer drags into swipe callbacks. Spread the result onto
 * an element that also has `touch-pan-y`, so the browser keeps vertical scrolling and
 * leaves horizontal gestures to us. Mostly-vertical drags are ignored.
 */
export function useSwipe({onSwipeLeft, onSwipeRight}: SwipeHandlers) {
    const start = useRef<{ x: number, y: number } | null>(null);

    const onPointerDown = useCallback((e: PointerEvent<HTMLElement>) => {
        if (!e.isPrimary) return;
        start.current = {x: e.clientX, y: e.clientY};
    }, []);

    const onPointerUp = useCallback((e: PointerEvent<HTMLElement>) => {
        const from = start.current;
        start.current = null;
        if (!from || !e.isPrimary) return;

        const dx = e.clientX - from.x;
        const dy = e.clientY - from.y;
        if (Math.abs(dx) < SWIPE_THRESHOLD || Math.abs(dx) < Math.abs(dy) * 1.5) return;

        if (dx < 0) {
            onSwipeLeft?.();
        } else {
            onSwipeRight?.();
        }
    }, [onSwipeLeft, onSwipeRight]);

    const onPointerCancel = useCallback(() => {
        start.current = null;
    }, []);

    return {onPointerDown, onPointerUp, onPointerCancel};
}
