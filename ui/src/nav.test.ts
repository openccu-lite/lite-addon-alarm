import {afterEach, describe, expect, it, vi} from 'vitest';

import {iconData, PATHS} from './icons.js';
import {NAVIGATION, navigationOf, store, stored} from './nav.js';

afterEach(() => vi.unstubAllGlobals());

describe('the navigation', () => {
    it('is the panel at the side unless the address or the browser says otherwise', () => {
        expect(NAVIGATION).toBe('sidebar');
        expect(navigationOf('', null)).toBe('sidebar');
        expect(navigationOf('?theme=dark&nav=header', null)).toBe('header');
        expect(navigationOf('?nav=sidebar', 'header')).toBe('sidebar');
        expect(navigationOf('?nav=tabs', 'header')).toBe('header');
        expect(navigationOf('', 'nonsense', 'header')).toBe('header');
        expect(navigationOf('', undefined, 'header')).toBe('header');
    });

    it('keeps a choice in the browser, and stands when the browser refuses', () => {
        const kept = new Map<string, string>();
        vi.stubGlobal('localStorage', {getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v)});
        store('alarm.nav-folded', '1');
        expect(stored('alarm.nav-folded')).toBe('1');
        expect(stored('alarm.nav')).toBeNull();
        const refuse = () => {
            throw new Error('refused');
        };
        vi.stubGlobal('localStorage', {getItem: refuse, setItem: refuse});
        store('alarm.nav-folded', '1');
        expect(stored('alarm.nav-folded')).toBeNull();
    });

    it('hands its pictures to the kit as icon data', () => {
        expect(iconData('area')).toEqual({paths: PATHS.area, mode: 'stroke', strokeWidth: 1.8});
        expect(iconData('nothing').paths).toEqual([]);
        for (const name of ['full', 'area', 'sensor', 'siren', 'log', 'alarm', 'help']) expect(PATHS[name]?.length, name).toBeGreaterThan(0);
    });
});
