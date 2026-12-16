import React from "react";
import {EnvelopeIcon} from "@heroicons/react/24/outline";
import {ChassisLinkButton} from "./ChassisLinkButton.tsx";

export interface NewsletterButtonProps {
    className?: string;
}

/** NewsletterButton opens the newsletter sign-up page from the Pokédex chassis. */
export const NewsletterButton: React.FC<NewsletterButtonProps> = ({className}) => (
    <ChassisLinkButton to="/newsletter" label="Pokémon of the Week newsletter" icon={EnvelopeIcon} className={className}/>
);
