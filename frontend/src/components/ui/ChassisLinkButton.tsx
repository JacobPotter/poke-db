import React, {useContext} from "react";
import {Link, useInRouterContext} from "react-router-dom";
import {DarkModeContext} from "../../context/DarkModeContext.tsx";

export interface ChassisLinkButtonProps {
    to: string;
    label: string;
    icon: React.ComponentType<React.SVGProps<SVGSVGElement>>;
    /** A picture to show instead of the icon. */
    image?: string;
    className?: string;
}

/**
 * ChassisLinkButton is a hardware push button on the Pokédex chassis that
 * links to a page, styled to match RefreshButton. Outside a router (e.g.
 * isolated component tests) it falls back to a plain link.
 */
export const ChassisLinkButton: React.FC<ChassisLinkButtonProps> = ({to, label, icon: Icon, image, className = ""}) => {
    const {dark} = useContext(DarkModeContext);
    const inRouter = useInRouterContext();

    // focus-visible: the ring shows for keyboard focus, not after a mouse click.
    const classes = `group relative inline-flex items-center justify-center h-11 w-11 md:h-7 md:w-7 rounded-full p-1 cursor-pointer transition-colors duration-300 focus:outline-none focus-visible:ring-2 focus-visible:ring-amber-400 focus-visible:ring-offset-1 shadow-inner select-none ${
        dark
            ? "bg-slate-950/90 border border-slate-700/80 hover:border-slate-500"
            : "bg-red-950/90 border border-red-900/80 hover:border-red-700"
    } ${className}`;

    const knob = (
        <span
            className={`inline-flex items-center justify-center h-8 w-8 md:h-5 md:w-5 rounded-full transform transition-all duration-200 shadow-md active:scale-95 group-hover:scale-105 ${
                dark
                    ? "bg-gradient-to-b from-amber-300 to-amber-500 text-slate-950"
                    : "bg-gradient-to-b from-slate-200 to-slate-400 text-slate-800"
            }`}
        >
            {image ? (
                <img src={image} alt="" className="w-8 h-8 md:w-5 md:h-5 object-contain [image-rendering:pixelated]"/>
            ) : (
                <Icon className="w-5 h-5 md:w-3.5 md:h-3.5" aria-hidden="true"/>
            )}
        </span>
    );

    return inRouter ? (
        <Link to={to} aria-label={label} title={label} className={classes}>{knob}</Link>
    ) : (
        <a href={to} aria-label={label} title={label} className={classes}>{knob}</a>
    );
};
