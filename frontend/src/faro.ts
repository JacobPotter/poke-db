// Grafana Faro browser telemetry: JavaScript errors, Core Web Vitals and
// traces, sent to the cluster's Alloy Faro receiver. Requests to /api are
// same-origin, so they carry a traceparent header and join the API's trace.
// Uses the plain web SDK: @grafana/faro-react's peer range needs React Router 7.
import {
    ErrorsInstrumentation,
    initializeFaro as initializeFaroSdk,
    SessionInstrumentation,
    WebVitalsInstrumentation,
} from '@grafana/faro-web-sdk';
import {TracingInstrumentation} from '@grafana/faro-web-tracing';

const publicCollector = 'https://rum.webwizardssoftware.com/collect';
// LAN routes use the Gateway's HTTP listener (there's no LAN certificate).
const lanCollector = 'http://rum.webwizards-lab/collect';
const localHosts = new Set(['localhost', '127.0.0.1', '::1']);

let initialized = false;

export type DeploymentEnvironment = 'lan' | 'preview' | 'prod';

export function isLanHost(hostname: string): boolean {
    return hostname === 'webwizards-lab' || hostname.endsWith('.webwizards-lab');
}

export function getDeploymentEnvironment(hostname: string): DeploymentEnvironment {
    if (hostname.startsWith('pr-')) {
        return 'preview';
    }
    if (isLanHost(hostname)) {
        return 'lan';
    }
    return 'prod';
}

export function createFaroConfig(hostname: string, version: string) {
    if (localHosts.has(hostname)) {
        return undefined;
    }

    return {
        // By domain, not environment: a preview can be served on the LAN.
        url: isLanHost(hostname) ? lanCollector : publicCollector,
        app: {
            name: 'poke-db-frontend',
            version,
            environment: getDeploymentEnvironment(hostname),
        },
        // Drop query strings and fragments from every URL before an item leaves,
        // spans included. Requests aren't skipped: /api calls with a query string
        // still get a trace.
        beforeSend: sanitizeTelemetryItem,
        instrumentations: [
            // Required for tracing: the trace sampler keeps spans only for a sampled
            // session. The session ID lives in sessionStorage (per tab).
            new SessionInstrumentation(),
            new ErrorsInstrumentation(),
            new WebVitalsInstrumentation(),
            new TracingInstrumentation(),
        ],
    };
}

export function initializeFaroInBrowser(): void {
    if (initialized || typeof window === 'undefined') {
        return;
    }

    const config = createFaroConfig(
        window.location.hostname,
        import.meta.env.VITE_APP_VERSION ?? 'dev',
    );
    if (!config) {
        return;
    }

    initializeFaroSdk(config);
    initialized = true;
}

export function sanitizeTelemetryItem<T>(item: T): T {
    return sanitizeValue(item) as T;
}

function sanitizeValue(value: unknown, key = ''): unknown {
    if (Array.isArray(value)) {
        return value.map((entry) => sanitizeValue(entry));
    }
    if (value !== null && typeof value === 'object') {
        return Object.fromEntries(
            Object.entries(value).map(([entryKey, entryValue]) => [
                entryKey,
                sanitizeValue(entryValue, entryKey),
            ]),
        );
    }
    if (typeof value !== 'string') {
        return value;
    }

    if (isUrlField(key) && isUrl(value)) {
        return stripUrlParameters(value);
    }
    return value.replace(/https?:\/\/[^\s"'<>]+/g, (url) => stripUrlParameters(url));
}

function isUrlField(key: string): boolean {
    const normalizedKey = key.toLowerCase();
    return (
        normalizedKey.includes('url') ||
        normalizedKey === 'href' ||
        normalizedKey === 'target' ||
        normalizedKey === 'name'
    );
}

function isUrl(value: string): boolean {
    return value.startsWith('/') || /^[a-z][a-z\d+.-]*:\/\//i.test(value);
}

function stripUrlParameters(value: string): string {
    const trailingPunctuation = value.match(/[),.;]+$/)?.[0] ?? '';
    const candidate = trailingPunctuation ? value.slice(0, -trailingPunctuation.length) : value;
    try {
        const absolute = /^[a-z][a-z\d+.-]*:\/\//i.test(candidate);
        const url = new URL(candidate, 'https://faro.invalid');
        url.search = '';
        url.hash = '';
        const sanitized = absolute ? url.href : url.pathname;
        return `${sanitized}${trailingPunctuation}`;
    } catch {
        return value.replace(/[?#].*$/, '');
    }
}
