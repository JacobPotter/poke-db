import {FC, PropsWithChildren, ReactElement} from "react";
import {
    ArrowPathRoundedSquareIcon,
    ChartPieIcon,
    CircleStackIcon,
    Cog6ToothIcon,
    DocumentTextIcon,
    InformationCircleIcon,
    UserIcon
} from "@heroicons/react/24/outline";
import {CubeIcon} from "@heroicons/react/16/solid";

interface TabButtonProps {
    onClick?: () => void;
    type?: "info" | "details" | "other" | "refresh" | "profile" | "settings" | "data";
    pulse?: boolean;
    label?: string;
    /** Visible text under md, next to the icon; the full `label` stays the accessible name. */
    shortLabel?: string;
    /** Keeps `shortLabel` visible from md up too, where tabs are otherwise icons only. */
    labelOnDesktop?: boolean;
    className?: string;
}

export const TabButton: FC<TabButtonProps> = ({onClick, type, pulse, label, shortLabel, labelOnDesktop, className = ""}) => {
    let content: ReactElement | undefined;
    let buttonLabel = label;

    switch (type) {
        case "info":
            content = <InformationCircleIcon data-testid={"info-icon"} className={'text-sky-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Summary";
            break;
        case "details":
            content = <DocumentTextIcon className={'text-emerald-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Details";
            break;
        case "other":
            content = <ChartPieIcon className={'text-amber-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Evolutions";
            break;
        case "refresh":
            content = <ArrowPathRoundedSquareIcon className={'text-violet-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Refresh";
            break;
        case "profile":
            content = <UserIcon className={'text-sky-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Profile";
            break;
        case "settings":
            content = <Cog6ToothIcon className={'text-emerald-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Settings";
            break;
        case "data":
            content = <CircleStackIcon className={'text-amber-100 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Data";
            break;
        default:
            content = <CubeIcon className={'text-slate-200 w-full h-full'}/>;
            buttonLabel = buttonLabel || "Tab";
            break;
    }

    // Classic Kanto 2x5 Keypad Mechanical Button Styling
    const baseColor = "bg-gradient-to-b from-sky-500 via-sky-600 to-sky-800 border border-sky-400/80 border-b-3 md:border-b-4 border-b-sky-950 hover:from-sky-400 hover:to-sky-700 text-white";

    return (
        <button
            type="button"
            aria-label={buttonLabel}
            title={buttonLabel}
            className={`${baseColor} rounded-md md:rounded-lg h-11 w-full min-w-0 md:h-8 lg:h-9 transition-all duration-100 flex items-center justify-center gap-1.5 px-1.5 short:gap-1 short:px-1 narrow:flex-col narrow:gap-0.5 narrow:px-0.5 ${labelOnDesktop ? "md:gap-1.5" : "md:gap-0"} md:p-1 focus:outline-none focus:ring-2 focus:ring-amber-300 shadow-md ${
                pulse
                    ? "ring-2 ring-amber-400 bg-sky-500 shadow-[0_0_12px_rgba(251,191,36,0.8)] md:scale-105 brightness-110"
                    : "opacity-90 hover:opacity-100 hover:brightness-105 active:border-b-1 active:translate-y-0.5 active:shadow-inner"
            } ${className}`}
            onClick={onClick}
        >
            <div
                className={`w-5 h-5 shrink-0 narrow:w-4 narrow:h-4 ${labelOnDesktop ? "" : "md:w-full md:h-full md:p-0.5"} flex items-center justify-center ${pulse ? "animate-pulse" : ""}`}>
                {content}
            </div>
            {shortLabel && (
                <span className={`${labelOnDesktop ? "" : "md:hidden"} min-w-0 truncate font-mono font-bold text-xs`}>{shortLabel}</span>
            )}
        </button>
    );
};

/**
 * How the bar lays out its children below md: `row` is a flex row (the Pokémon navigator, `[‹][thumbnails][›]`),
 * `thirds` gives three tabs equal thirds of the width. From md up both are the desktop flex row.
 */
export type TabButtonLayout = "row" | "thirds";

const BAR_LAYOUT_CLASSES: Record<TabButtonLayout, string> = {
    row: "flex gap-1 md:gap-0 min-w-0",
    thirds: "grid grid-cols-3 gap-1.5 md:flex md:gap-0",
};

export const TabButtonContainer: FC<PropsWithChildren<{ className?: string, layout?: TabButtonLayout }>> = ({
                                                                                                             children,
                                                                                                             className = "",
                                                                                                             layout = "row"
                                                                                                         }) => {
    return (
        <div
            data-testid="tab-button-keypad-grid"
            className={`flex w-full shrink-0 bg-slate-300 dark:bg-slate-950 p-0.5 short:p-0.5 sm:p-1.5 md:p-2 squat:p-1 rounded-xl border-2 border-slate-400 dark:border-slate-800 shadow-inner justify-center items-center ${className}`}
        >
            <div data-testid="tab-button-mobile-touch-bar"
                 className={`w-full items-center justify-center ${BAR_LAYOUT_CLASSES[layout]}`}>
                {children}
            </div>
        </div>
    );
};

TabButtonContainer.displayName = "TabButtonContainer";
TabButton.displayName = "TabButton";
