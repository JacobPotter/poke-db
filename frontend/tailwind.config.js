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
            },
            fontSize: {
                'xxs': ['0.6rem', '0.8rem'],
            }
        },
    },
    plugins: [],
}

