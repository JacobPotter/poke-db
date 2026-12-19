import React, {useContext} from "react";
import {QueryClientContext} from "@tanstack/react-query";
import {UserCircleIcon} from "@heroicons/react/24/outline";
import {useKnownAccount} from "@/query/hooks/useAccount.ts";
import {ChassisLinkButton} from "./ChassisLinkButton.tsx";

export interface AccountButtonProps {
    className?: string;
}

/**
 * AccountButton opens the account page (sign in, or the signed-in account)
 * from the Pokédex chassis. It shows the account's avatar once it has one.
 * Outside a query client (e.g. isolated component tests) it is the plain icon.
 */
export const AccountButton: React.FC<AccountButtonProps> = (props) =>
    useContext(QueryClientContext) ? <AvatarButton {...props}/> : <PlainButton {...props}/>;

function AvatarButton(props: AccountButtonProps) {
    return <PlainButton {...props} image={useKnownAccount().data?.avatar?.spriteUrl || undefined}/>;
}

function PlainButton({className, image}: AccountButtonProps & { image?: string }) {
    return <ChassisLinkButton to="/account" label="Your account" icon={UserCircleIcon} image={image}
                              className={className}/>;
}
