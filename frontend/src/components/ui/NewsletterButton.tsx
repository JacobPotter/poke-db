import React, {useContext} from "react";
import {Link, useInRouterContext} from "react-router-dom";
import {EnvelopeIcon} from "@heroicons/react/24/outline";
import {DarkModeContext} from "../../context/DarkModeContext.tsx";

export interface NewsletterButtonProps {
    className?: string;
}

const LABEL = "Pokémon of the Week newsletter";

/**
 * NewsletterButton is a hardware push button on the Pokédex chassis that opens
 * the newsletter sign-up page. Outside a router (e.g. isolated component tests)
 * it falls back to a plain link.
 */
export const NewsletterButton: React.FC<NewsletterButtonProps> = ({className = ""}) => {
    const {dark} = useContext(DarkModeContext);
    const inRouter = useInRouterContext();

    const classes = `group relative inline-flex items-center justify-center h-6 w-6 sm:h-7 sm:w-7 rounded-full p-0.5 sm:p-1 cursor-pointer transition-colors duration-300 focus:outline-none focus:ring-2 focus:ring-amber-400 focus:ring-offset-1 shadow-inner select-none ${
        dark
            ? "bg-slate-950/90 border border-slate-700/80 hover:border-slate-500"
            : "bg-red-950/90 border border-red-900/80 hover:border-red-700"
    } ${className}`;

    const knob = (
        <span
            className={`inline-flex items-center justify-center h-5 w-5 rounded-full transform transition-all duration-200 shadow-md active:scale-95 group-hover:scale-105 ${
                dark
                    ? "bg-gradient-to-b from-amber-300 to-amber-500 text-slate-950"
                    : "bg-gradient-to-b from-slate-200 to-slate-400 text-slate-800"
            }`}
        >
            <EnvelopeIcon className="w-3 h-3 sm:w-3.5 sm:h-3.5" aria-hidden="true"/>
        </span>
    );

    return inRouter ? (
        <Link to="/newsletter" aria-label={LABEL} title={LABEL} className={classes}>{knob}</Link>
    ) : (
        <a href="/newsletter" aria-label={LABEL} title={LABEL} className={classes}>{knob}</a>
    );
};
