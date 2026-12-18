import React, {PropsWithChildren} from "react";
import {Sizeable} from "@/models/general.ts";
import {Loadable} from "@/models/interfaces.ts";
import {SkeletonIcon, SkeletonText} from "../Skeletons.tsx";
import {SwipeHandlers, useSwipe} from "@/hooks/useSwipe.ts";

const LeftScreenLoading: React.FC = () => {
    return <div
        className="flex flex-col space-y-4 sm:space-y-6 md:space-y-8 items-center justify-center animate-pulse py-2">
        <SkeletonText thick/>
        <SkeletonIcon/>
        <div className="grid grid-cols-2 gap-2 md:gap-4 w-full justify-stretch">
            <SkeletonText/>
            <SkeletonText/>
            <SkeletonText/>
            <SkeletonText/>
        </div>
    </div>
}

const RightScreenLoading: React.FC = () => {
    return (
        <div
            className="grid grid-cols-3 md:grid-cols-2 lg:grid-cols-3 gap-2 sm:gap-2.5 md:gap-3 p-1 sm:p-2 md:p-2.5 animate-pulse items-center justify-center h-full">
            {/* Mobile: 3 skeleton tiles (< md) */}
            <div className="contents md:hidden">
                {Array.from({length: 3}).map((_, i) => (
                    <div key={`mob-${i}`}
                         className="aspect-square w-full rounded-xl bg-sky-100 dark:bg-slate-800/80 p-1 sm:p-1.5 flex items-center justify-center shadow-inner min-w-0 min-h-0">
                        <SkeletonIcon className="w-8 h-8 sm:w-10 sm:h-10 rounded-full opacity-60"/>
                    </div>
                ))}
            </div>
            {/* Desktop: 6 skeleton tiles (>= md) */}
            <div className="contents hidden md:contents">
                {Array.from({length: 6}).map((_, i) => (
                    <div key={`desk-${i}`}
                         className="aspect-square w-full rounded-xl bg-sky-100 dark:bg-slate-800/80 p-1.5 md:p-2 flex items-center justify-center shadow-inner min-w-0 min-h-0">
                        <SkeletonIcon className="w-10 h-10 md:w-12 md:h-12 lg:w-14 lg:h-14 rounded-full opacity-60"/>
                    </div>
                ))}
            </div>
        </div>
    );
};

interface ScreenLabel {
    /** Accessible name of the screen's scroll area. The area is always a focus stop (tabIndex 0): Safari doesn't make
     *  overflowing scrollers focusable, and the page itself never scrolls, so this is how keyboards reach the content. */
    label?: string;
}

export const LeftScreenContainer: React.FC<PropsWithChildren<Loadable & SwipeHandlers & ScreenLabel>> = ({
                                                                                              children,
                                                                                              loading,
                                                                                              onSwipeLeft,
                                                                                              onSwipeRight,
                                                                                              label = "Main screen"
                                                                                          }) => {
    const swipeHandlers = useSwipe({onSwipeLeft, onSwipeRight});
    const swipeable = Boolean(onSwipeLeft || onSwipeRight);
    return (
        <div data-testid="left-screen-container"
             {...(swipeable ? swipeHandlers : {})}
             className={`flex flex-col justify-between w-full h-auto md:h-full min-h-0 flex-1 flex-grow ${swipeable ? "touch-pan-y" : ""}`}>
            {/* Unified Screen Housing: Johto Upper Lid on mobile (< md), Kanto White Beveled Housing on desktop (>= md) */}
            <div
                className="flex flex-col justify-between bg-slate-200 dark:bg-slate-800/90 dark:md:bg-slate-300 border-2 md:border-4 border-slate-400 dark:border-slate-700 dark:md:border-slate-400 rounded-xl md:rounded-2xl p-1 short:p-1 sm:p-2 md:p-3 squat:p-2 shadow-xl min-h-0 md:h-full flex-1 flex-grow relative">
                {/* Desktop Top Bezel Sensor Dots (>= md) */}
                <div aria-hidden="true" className="hidden md:flex squat:hidden justify-center items-center gap-4 pb-1.5 shrink-0">
                    <div className="w-2.5 h-2.5 rounded-full bg-red-600 border border-red-800 shadow-sm"></div>
                    <div className="w-2.5 h-2.5 rounded-full bg-red-600 border border-red-800 shadow-sm"></div>
                </div>

                {/* Inner Screen Viewport: the only part of the upper lid that scrolls. It needs its own
                    touch-pan-y: a scroll container ignores its ancestors' touch-action, so without it the browser
                    takes a sideways swipe as a pan and sends pointercancel instead of pointerup. The outer
                    container keeps it too, for swipes that start on the bezel. */}
                <div
                    role="region"
                    aria-label={label}
                    tabIndex={0}
                    className={`focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-amber-400 flex-grow flex-1 flex flex-col justify-between md:border-2 md:border-sky-400 dark:md:border-slate-700/80 bg-sky-200 dark:bg-slate-900/95 text-slate-900 dark:text-sky-50 md:shadow-inner md:rounded-xl p-1.5 sm:p-2 md:p-2.5 overflow-y-auto overscroll-contain overflow-x-hidden min-h-0 ${swipeable ? "touch-pan-y" : ""}`}>
                    {loading ? <LeftScreenLoading/> : children}
                </div>

                {/* Desktop Bottom Bezel Controls (>= md) */}
                <div aria-hidden="true" className="hidden md:flex justify-between items-center pt-1.5 px-1 shrink-0">
                    {/* Lower-left pulsing red LED indicator */}
                    <div className="flex items-center gap-1.5">
                        <div
                            className="w-3.5 h-3.5 rounded-full bg-red-600 ring-2 ring-red-400 border border-black/40 shadow-md"></div>
                        <span
                            className="text-xs font-mono font-bold tracking-wider text-slate-700 uppercase">Signal</span>
                    </div>

                    {/* Center Speaker Slits */}
                    <div className="flex flex-col gap-1 w-12 sm:w-16">
                        <div className="h-1 bg-slate-600/80 rounded-full shadow-inner"></div>
                        <div className="h-1 bg-slate-600/80 rounded-full shadow-inner"></div>
                        <div className="h-1 bg-slate-600/80 rounded-full shadow-inner"></div>
                    </div>

                    {/* Bottom-right acoustic speaker grille */}
                    <div className="flex flex-col gap-0.5 w-10">
                        <div className="h-0.5 bg-slate-700/70 rounded-full"></div>
                        <div className="h-0.5 bg-slate-700/70 rounded-full"></div>
                        <div className="h-0.5 bg-slate-700/70 rounded-full"></div>
                        <div className="h-0.5 bg-slate-700/70 rounded-full"></div>
                    </div>
                </div>

            </div>
        </div>
    );
};

export const RightScreenContainer: React.FC<PropsWithChildren<Sizeable & Loadable & ScreenLabel>> = ({
                                                                                           children,
                                                                                           loading = false,
                                                                                           size = 'small',
                                                                                           label = "Details screen"
                                                                                       }) => (
    // Flexes into the height the clamshell or desktop panel leaves it, and scrolls inside at every size.
    <div
        data-testid="right-screen-container"
        role="region"
        aria-label={label}
        tabIndex={0}
        className={`focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-amber-400 min-h-0 border-slate-400 dark:border-slate-700/80 border-2 md:border-4 bg-sky-200 dark:bg-slate-900/95 text-slate-900 dark:text-sky-50 shadow-inner rounded-xl md:rounded-2xl overflow-y-auto overscroll-contain overflow-x-hidden p-1.5 sm:p-2 md:p-2.5 lg:p-3 flex-1 flex-grow flex flex-col justify-between w-full md:h-full ${size === 'small' ? "md:row-span-5" : 'md:row-span-6'}`}>
        {loading ? <RightScreenLoading/> : children}
    </div>
);

LeftScreenContainer.displayName = "LeftScreenContainer";
RightScreenContainer.displayName = "RightScreenContainer";
