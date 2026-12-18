import {useId} from "react";

export interface FieldProps {
    label: string;
    type: "email" | "password";
    name: string;
    value: string;
    onChange: (value: string) => void;
    autoComplete: string;
    invalid?: boolean;
    placeholder?: string;
}

/**
 * Field is a labelled input on the Pokédex screen. Each copy of the screen
 * gets its own id, so the label stays tied to its own input.
 */
export function Field({label, type, name, value, onChange, autoComplete, invalid, placeholder}: FieldProps) {
    const id = useId();
    return (
        <div className="flex flex-col gap-1">
            <label htmlFor={id} className="text-xs sm:text-sm font-semibold text-sky-800 dark:text-sky-200">{label}</label>
            <input
                id={id}
                name={name}
                type={type}
                required
                autoComplete={autoComplete}
                placeholder={placeholder}
                value={value}
                onChange={(e) => onChange(e.target.value)}
                aria-invalid={invalid}
                className="w-full bg-sky-100 dark:bg-sky-900/80 border border-sky-300 dark:border-sky-600/60 focus:border-amber-400 focus:ring-2 focus:ring-amber-400/40 text-slate-900 dark:text-white placeholder-sky-700 dark:placeholder-sky-400 p-1.5 sm:p-2 min-h-11 md:min-h-[auto] rounded-xl text-xs sm:text-sm font-mono shadow-inner outline-none transition-all"
            />
        </div>
    );
}

/** FormError is the message under a form when a request fails. */
export function FormError({message}: { message: string }) {
    return (
        <p role="alert" className="text-xs sm:text-sm text-amber-800 dark:text-amber-300">{message}</p>
    );
}

export const PRIMARY_BUTTON =
    "min-h-11 md:min-h-[auto] py-2 px-3 bg-amber-400 hover:bg-amber-300 active:scale-98 disabled:opacity-60 disabled:cursor-wait text-slate-950 font-bold uppercase tracking-wider rounded-xl shadow-md transition-all text-xs sm:text-sm";

export const SECONDARY_BUTTON =
    "min-h-11 md:min-h-[auto] py-1.5 px-3 bg-sky-100 dark:bg-sky-900/80 hover:bg-sky-200 dark:hover:bg-sky-800 border border-sky-300 dark:border-sky-600/60 disabled:opacity-60 disabled:cursor-wait text-slate-900 dark:text-sky-50 font-semibold rounded-xl transition-all text-xs sm:text-sm";

// min-h-full, not h-full: a form taller than its screen must grow and scroll, or centring cuts its heading off.
export const FORM = "flex flex-col justify-center gap-3 min-h-full shrink-0 w-full font-mono text-slate-900 dark:text-sky-50 p-1 sm:p-2";

export const LINK = "underline text-amber-800 dark:text-amber-300 hover:text-amber-900 dark:hover:text-amber-200";
