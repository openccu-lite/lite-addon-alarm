import {describe, expect, it} from 'vitest';

import {docUrl, TOPICS} from './help.js';
import {parseRoute, routeHash, sameRoute, START, TABS} from './route.js';

describe('the route in the address', () => {
    it('names a tab, and the area for the tabs that show one', () => {
        expect(parseRoute('#/log')).toEqual({tab: 'log', item: ''});
        expect(parseRoute('#log')).toEqual({tab: 'log', item: ''});
        expect(parseRoute('#/sensors/haus')).toEqual({tab: 'sensors', item: 'haus'});
        expect(parseRoute('#/outputs/haus-und-hof?x=1')).toEqual({tab: 'outputs', item: 'haus-und-hof'});
        expect(parseRoute('#/log/garage')).toEqual({tab: 'log', item: 'garage'});
        expect(parseRoute('#/controls/garage')).toEqual({tab: 'controls', item: 'garage'});
        // an area after a tab that shows none is not part of the route
        expect(parseRoute('#/areas/haus')).toEqual({tab: 'areas', item: ''});
        expect(parseRoute('#/dashboard/x')).toEqual({tab: 'dashboard', item: ''});
        expect(parseRoute('#/sensors/b%C3%BCro')).toEqual({tab: 'sensors', item: 'büro'});
        // what cannot be decoded names nothing
        expect(parseRoute('#/sensors/%E0%A4%A')).toEqual({tab: 'sensors', item: ''});
    });
    it('answers null for what the page does not have', () => {
        for (const h of ['', '#', '#/', '#/nonsense', '#/Sensors', '#//sensors']) expect(parseRoute(h)).toBeNull();
    });
    it('writes the hash the one way', () => {
        expect(routeHash(START)).toBe('#/dashboard');
        expect(routeHash({tab: 'sensors', item: 'büro'})).toBe('#/sensors/b%C3%BCro');
        expect(routeHash({tab: 'areas', item: 'haus'})).toBe('#/areas');
        expect(routeHash({tab: 'log', item: ''})).toBe('#/log');
        for (const tab of TABS) expect(parseRoute(routeHash({tab, item: 'x'}))!.tab).toBe(tab);
        expect(sameRoute({tab: 'areas', item: 'a'}, {tab: 'areas', item: 'b'})).toBe(true);
        expect(sameRoute({tab: 'log', item: 'a'}, {tab: 'log', item: 'b'})).toBe(false);
    });
});

describe('the guide', () => {
    it('is linked in the page\'s language, English for any other', () => {
        expect(docUrl('de', 'states')).toBe('docs/de/#states');
        expect(docUrl('en', 'states')).toBe('docs/en/#states');
        expect(docUrl('fr', 'log')).toBe('docs/en/#log');
        expect(new Set(TOPICS).size).toBe(TOPICS.length);
    });
});
