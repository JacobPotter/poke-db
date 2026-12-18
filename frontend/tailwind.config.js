/** @type {import('tailwindcss').Config} */

import defaultTheme from 'tailwindcss/defaultTheme';

export default {
    content: [
        "./index.html",
        "./src/**/*.{js,ts,jsx,tsx}",
    ],
    darkMode: "class",
    theme: {
        screens: {
            'xxs': '300px',
            // Wide enough for a three-stage evolution row (375px phones and up).
            'phone': '370px',
            'xs': '414px',
            ...defaultTheme.screens,
            // The two-screen desktop Pokédex needs width and height: phones in landscape
            // (wide but under 500px tall) keep the clamshell. Keep in step with DESKTOP_MEDIA_QUERY.
            'md': {raw: '(min-width: 768px) and (min-height: 501px)'},
        },
        extend: {
            fontFamily: {
                mono: ["Source Code Pro", "monospace"],
                monofett: "Monofett"
            },
            screens: {
                '3xl': '1920px',
                // Devices with a real hover (mouse, trackpad); touch screens leave hover styles stuck on.
                'can-hover': {raw: '(hover: hover)'},
                // Phones in landscape: the clamshell lays its halves side by side.
                'short': {raw: '(orientation: landscape) and (max-height: 500px)'},
                // The two-screen desktop Pokédex in a window under 580px tall: shrink decoration so the screens keep their size.
                // Nothing styled with it applies at 580px and up, so the desktop look there is unchanged.
                'squat': {raw: '(min-width: 768px) and (min-height: 501px) and (max-height: 579px)'},
                // Phones tall enough to spare room for decoration (the clamshell's chin Pokéball).
                'tall': {raw: '(min-height: 800px)'},
            },
            fontSize: {
                'xxs': ['0.6rem', '0.8rem'],
            }
        },
    },
    plugins: [],
}

