import React from "react";
import {HomeIcon} from "@heroicons/react/24/outline";
import {ChassisLinkButton} from "./ChassisLinkButton.tsx";

export interface HomeButtonProps {
    className?: string;
}

/** HomeButton returns to the Pokédex from a page outside it, such as the newsletter. */
export const HomeButton: React.FC<HomeButtonProps> = ({className}) => (
    <ChassisLinkButton to="/pokemon/stats" label="Back to Pokédex" icon={HomeIcon} className={className}/>
);
