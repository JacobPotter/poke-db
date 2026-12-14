import {describe, expect, it, vi} from 'vitest';
import {createFaroConfig, getDeploymentEnvironment, sanitizeTelemetryItem} from '../faro';

vi.mock('@grafana/faro-web-sdk', () => ({
    SessionInstrumentation: class SessionInstrumentation {},
    ErrorsInstrumentation: class ErrorsInstrumentation {},
    WebVitalsInstrumentation: class WebVitalsInstrumentation {},
    initializeFaro: vi.fn(),
}));

vi.mock('@grafana/faro-web-tracing', () => ({
    TracingInstrumentation: class TracingInstrumentation {},
}));

describe('Faro configuration', () => {
    it.each([
        ['poke-db.webwizards-lab', 'lan'],
        ['pr-42.poke-db.webwizards-lab', 'preview'],
        ['pr-42.poke-db.webwizardssoftware.com', 'preview'],
        ['poke-db.webwizardssoftware.com', 'prod'],
        ['webwizards-lab.webwizardssoftware.com', 'prod'],
    ])('classifies %s as %s', (hostname, environment) => {
        expect(getDeploymentEnvironment(hostname)).toBe(environment);
    });

    it('uses the HTTP LAN receiver for every LAN host, previews included', () => {
        for (const hostname of ['poke-db.webwizards-lab', 'pr-42.poke-db.webwizards-lab']) {
            expect(createFaroConfig(hostname, 'sha-test')?.url).toBe('http://rum.webwizards-lab/collect');
        }
        for (const hostname of ['poke-db.webwizardssoftware.com', 'pr-42.poke-db.webwizardssoftware.com']) {
            expect(createFaroConfig(hostname, 'sha-test')?.url).toBe('https://rum.webwizardssoftware.com/collect');
        }
    });

    it('sets app metadata and limits collection to errors, vitals and traces', () => {
        const config = createFaroConfig('poke-db.webwizardssoftware.com', 'sha-test');

        expect(config?.app).toEqual({name: 'poke-db-frontend', version: 'sha-test', environment: 'prod'});
        expect(config?.instrumentations.map(({constructor}) => constructor.name)).toEqual([
            'SessionInstrumentation',
            'ErrorsInstrumentation',
            'WebVitalsInstrumentation',
            'TracingInstrumentation',
        ]);
        expect(config).not.toHaveProperty('ignoreUrls');
    });

    it('is disabled for local development', () => {
        expect(createFaroConfig('localhost', 'dev')).toBeUndefined();
    });
});

describe('Faro URL privacy', () => {
    it('removes queries and fragments from URLs in nested telemetry', () => {
        expect(sanitizeTelemetryItem({
            meta: {page: {url: 'https://poke-db.webwizardssoftware.com/pokemon/stats?id=25#top'}},
            payload: {
                attributes: {'url.full': '/api/v1/pokemon?name=pikachu'},
                message: 'GET https://poke-db.webwizardssoftware.com/api/v1/pokemon?name=pikachu failed.',
            },
        })).toEqual({
            meta: {page: {url: 'https://poke-db.webwizardssoftware.com/pokemon/stats'}},
            payload: {
                attributes: {'url.full': '/api/v1/pokemon'},
                message: 'GET https://poke-db.webwizardssoftware.com/api/v1/pokemon failed.',
            },
        });
    });
});

describe('Faro span privacy', () => {
    it('removes queries from URL attributes in trace items', () => {
        const span = (url: string) => ({
            resourceSpans: [{scopeSpans: [{spans: [{attributes: [{key: 'http.url', value: {stringValue: url}}]}]}]}],
        });

        expect(sanitizeTelemetryItem({type: 'trace', payload: span('https://poke-db.webwizardssoftware.com/api/v1/pokemon?page=2&pageSize=6')}))
            .toEqual({type: 'trace', payload: span('https://poke-db.webwizardssoftware.com/api/v1/pokemon')});
    });
});
