import {capitalize} from "lodash";
import {apiErrorMessage} from "@/query/api/errors.ts";
import {Account, ProfilePokemon} from "@/models/account.ts";
import {Field, FormError, FormNote, PANEL, PRIMARY_BUTTON, SECONDARY_BUTTON, SECTION} from "./Field.tsx";
import {PokemonPicker} from "./PokemonPicker.tsx";
import {AccountPanels, PokemonSlot} from "./useAccountPanels.ts";

const SLOTS: { slot: PokemonSlot; title: string; label: string }[] = [
    {slot: "avatar", title: "Avatar", label: "avatar"},
    {slot: "favorite", title: "Favorite Pokémon", label: "favorite"},
];

export interface ProfilePanelProps {
    account: Account;
    panels: AccountPanels;
}

/** ProfilePanel edits the display name, avatar and favorite Pokémon, and signs out. */
export function ProfilePanel({account, panels: {profile, logout}}: ProfilePanelProps) {
    const since = new Date(account.createdAt).toLocaleDateString(undefined, {dateStyle: "long"});
    return (
        <div className={PANEL}>
            <section className="flex flex-col gap-0.5">
                <h2 className="text-base sm:text-lg font-bold break-words">{account.displayName || "Your account"}</h2>
                <p className="text-xs sm:text-sm break-all">{account.email}</p>
                <p className="text-xs text-sky-800 dark:text-sky-200/80">Member since {since}</p>
            </section>

            <form onSubmit={profile.onSubmit} className={SECTION}>
                <Field label="Display name" type="text" name="display-name" autoComplete="nickname" required={false}
                       maxLength={40} value={profile.displayName} onChange={profile.setDisplayName}/>
                {SLOTS.map(({slot, title, label}) => profile.picking === slot ? (
                    <PokemonPicker key={slot} label={label} selected={profile[slot]} search={profile.search}
                                   onSearchChange={profile.setSearch} onCancel={profile.closePicker}
                                   onChoose={(pokemon) => profile.choose(slot, pokemon)}/>
                ) : (
                    <ChosenPokemon key={slot} title={title} label={label} pokemon={profile[slot]}
                                   onChange={() => profile.openPicker(slot)}
                                   onRemove={() => profile.choose(slot, null)}/>
                ))}
                {profile.mutation.isError && <FormError message={apiErrorMessage(profile.mutation.error)}/>}
                {profile.mutation.isSuccess && !profile.dirty && <FormNote message="Profile saved."/>}
                <button type="submit" disabled={profile.mutation.isPending || !profile.dirty} className={PRIMARY_BUTTON}>
                    {profile.mutation.isPending ? "Saving…" : "Save profile"}
                </button>
            </form>

            <section className={SECTION}>
                {logout.isError && <FormError message={apiErrorMessage(logout.error)}/>}
                <button type="button" onClick={() => logout.mutate()} disabled={logout.isPending}
                        className={SECONDARY_BUTTON}>
                    {logout.isPending ? "Signing out…" : "Sign out"}
                </button>
            </section>
        </div>
    );
}

interface ChosenPokemonProps {
    title: string;
    label: string;
    pokemon: ProfilePokemon | null;
    onChange: () => void;
    onRemove: () => void;
}

function ChosenPokemon({title, label, pokemon, onChange, onRemove}: ChosenPokemonProps) {
    return (
        <div className="flex items-center gap-2">
            <div className="w-11 h-11 shrink-0 rounded-lg bg-white/70 dark:bg-sky-800/60 border border-sky-300 dark:border-sky-500/30 p-0.5">
                {pokemon?.spriteUrl && (
                    <img src={pokemon.spriteUrl} alt=""
                         className="w-full h-full object-contain [image-rendering:pixelated]"/>
                )}
            </div>
            <div className="flex-1 min-w-0">
                <h3 className="text-xs sm:text-sm font-bold text-sky-800 dark:text-sky-200">{title}</h3>
                <p className="text-xs sm:text-sm truncate">{pokemon ? capitalize(pokemon.name) : "None yet"}</p>
            </div>
            {pokemon && (
                <button type="button" onClick={onRemove} aria-label={`Remove your ${label}`}
                        className={SECONDARY_BUTTON}>
                    Remove
                </button>
            )}
            <button type="button" onClick={onChange} aria-label={`Choose your ${label}`} className={SECONDARY_BUTTON}>
                {pokemon ? "Change" : "Choose"}
            </button>
        </div>
    );
}
