import {ReactNode} from "react";
import {CheckCircleIcon, ExclamationTriangleIcon} from "@heroicons/react/24/outline";

export interface ResultProps {
    ok?: boolean;
    title: string;
    message: string;
    children?: ReactNode;
}

/** Result shows the outcome of a newsletter request on the Pokédex screen. */
export function Result({ok = false, title, message, children}: ResultProps) {
    const Icon = ok ? CheckCircleIcon : ExclamationTriangleIcon;
    return (
        <div role={ok ? "status" : "alert"}
             className="flex flex-col items-center justify-center text-center gap-2 h-full font-mono text-slate-900 dark:text-sky-50 p-2">
            <Icon className={`w-10 h-10 ${ok ? "text-emerald-800 dark:text-emerald-300" : "text-amber-800 dark:text-amber-300"}`}/>
            <h2 className="text-base sm:text-lg font-bold">{title}</h2>
            <p className="text-xs sm:text-sm text-slate-900 dark:text-sky-100">{message}</p>
            {children}
        </div>
    );
}
