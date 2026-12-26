import React from "react";
import {UserCircleIcon} from "@heroicons/react/24/outline";
import {ChassisLinkButton} from "./ChassisLinkButton.tsx";

export interface AccountButtonProps {
    className?: string;
}

/** AccountButton opens the account page (sign in, or the signed-in account) from the Pokédex chassis. */
export const AccountButton: React.FC<AccountButtonProps> = ({className}) => (
    <ChassisLinkButton to="/account" label="Your account" icon={UserCircleIcon} className={className}/>
);
