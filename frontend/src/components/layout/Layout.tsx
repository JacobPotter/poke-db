import {Outlet} from "react-router-dom";
import {useContext} from "react";
import {DarkModeContext} from "../../context/DarkModeContext.tsx";

function Layout() {
    const {dark} = useContext(DarkModeContext);
    return (
        <div
            className={`${dark ? "dark" : ""} w-full h-screen supports-[height:100dvh]:h-dvh overflow-hidden`}>
            {/* The page is exactly one viewport tall at every size and never scrolls: only the Pokédex screens
                scroll inside. h-dvh sits behind supports-[]: Tailwind emits .h-dvh before .h-screen, so a plain pair would
                always resolve to 100vh, while browsers without dvh (iOS < 15.4, Chrome < 108) still get 100vh. */}
            <div
                className="bg-slate-100 dark:bg-slate-950 text-slate-900 dark:text-slate-100 h-full w-full flex flex-col justify-center items-center p-1 sm:p-1.5 md:p-1.5 lg:p-2 transition-colors">
                <main
                    className="w-full flex-grow flex items-stretch md:items-center justify-center min-h-0 md:h-full md:max-h-full md:overflow-hidden">
                    <Outlet/>
                </main>
            </div>
        </div>
    );
}

export default Layout;
