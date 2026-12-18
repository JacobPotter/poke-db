import Pokedex from "../ui/pokedex/Pokedex.tsx";
import {ComingSoon} from "../ui/ComingSoon.tsx";
import {ArrowLeftIcon, ArrowRightIcon} from "@heroicons/react/24/outline";

export function EvolutionsPage() {
    return (
        <Pokedex>
            <Pokedex.LeftScreen><ComingSoon/></Pokedex.LeftScreen>
            <Pokedex.LeftControls
                statusText="EVOLUTIONS"
                statusLabel="Mode"
            />
            <Pokedex.RightScreen size={'large'}><ComingSoon/></Pokedex.RightScreen>
            {/* These tabs and Previous/Next have no actions yet: hide the dead tab row on phones, and say they're off */}
            <Pokedex.TabButtons className="hidden md:flex">
                <Pokedex.TabButton type={'info'} label="Summary"/>
                <Pokedex.TabButton type={'details'} label="Details"/>
                <Pokedex.TabButton type={'other'} label="Evolutions"/>
                <Pokedex.TabButton type={'refresh'} label="Refresh"/>
            </Pokedex.TabButtons>
            <Pokedex.KeyboardButtons size={"small"} className="hidden md:flex">
                <div className="flex items-center justify-between w-full gap-2">
                    <Pokedex.DualPillVents className="hidden sm:flex short:hidden flex-shrink-0"/>
                    <Pokedex.KeyboardButton
                        prefixIcon={<ArrowLeftIcon className="w-4 h-4"/>}
                        variant="silver"
                        className="flex-1"
                        disabled
                    >
                        Previous
                    </Pokedex.KeyboardButton>
                    <Pokedex.KeyboardButton
                        suffixIcon={<ArrowRightIcon className="w-4 h-4"/>}
                        variant="silver"
                        className="flex-1"
                        disabled
                    >
                        Next
                    </Pokedex.KeyboardButton>
                </div>
            </Pokedex.KeyboardButtons>
        </Pokedex>
    );
}
