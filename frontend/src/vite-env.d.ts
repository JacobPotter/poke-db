/// <reference types="vite/client" />

interface ImportMetaEnv {
    // Image tag from the Docker VERSION build arg, reported as Faro app.version.
    readonly VITE_APP_VERSION?: string
}
