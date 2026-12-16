import React from "react";
import {useInRouterContext, useMatch} from "react-router-dom";
import {HomeButton} from "./HomeButton.tsx";
import {NewsletterButton} from "./NewsletterButton.tsx";

/**
 * PokedexNavButton is the chassis button that changes with the page: the
 * newsletter button on the Pokédex, and a home button on the newsletter page.
 */
export const PokedexNavButton: React.FC = () =>
    useInRouterContext() ? <RoutedNavButton/> : <NewsletterButton/>;

function RoutedNavButton() {
    return useMatch("/newsletter") ? <HomeButton/> : <NewsletterButton/>;
}
