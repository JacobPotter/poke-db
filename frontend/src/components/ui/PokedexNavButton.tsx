import React from "react";
import {useInRouterContext, useMatch} from "react-router-dom";
import {AccountButton} from "./AccountButton.tsx";
import {HomeButton} from "./HomeButton.tsx";
import {NewsletterButton} from "./NewsletterButton.tsx";

/**
 * PokedexNavButton is the chassis buttons that change with the page: the
 * newsletter and account buttons on the Pokédex, and a home button on the
 * newsletter and account pages.
 */
export const PokedexNavButton: React.FC = () =>
    useInRouterContext() ? <RoutedNavButton/> : <PokedexPageButtons/>;

function RoutedNavButton() {
    const newsletter = useMatch("/newsletter");
    const account = useMatch("/account");
    return newsletter || account ? <HomeButton/> : <PokedexPageButtons/>;
}

function PokedexPageButtons() {
    return (
        <>
            <NewsletterButton/>
            <AccountButton/>
        </>
    );
}
