import {readdirSync, readFileSync} from 'node:fs';
import {describe, expect, it} from 'vitest';

import {MESSAGES} from './messages.js';

type Text = string | {one: string; other: string};
const texts = (v: Text | undefined) => (v === undefined ? [] : typeof v === 'string' ? [v] : [v.one, v.other]);
const has = (key: string) => {
    const e = MESSAGES[key] as {de?: Text; en?: Text} | undefined;
    return texts(e?.de).length > 0 && texts(e?.en).length > 0 && [...texts(e?.de), ...texts(e?.en)].every((s) => s.length > 0);
};

describe('messages', () => {
    const dir = process.cwd() + '/src/';
    const used = new Set<string>();
    for (const f of readdirSync(dir).filter((f) => f.endsWith('.svelte') || (f.endsWith('.ts') && !f.endsWith('.test.ts') && f !== 'messages.ts'))) {
        const src = readFileSync(dir + f, 'utf8');
        for (const m of src.matchAll(/\bt\((?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")/g)) used.add((m[1] ?? m[2]!).replace(/\\'/g, "'"));
    }

    it('has every text of the page in German and English', () => {
        expect(used.size).toBeGreaterThan(200);
        expect([...used].filter((k) => !has(k))).toEqual([]);
    });
    it('has no text the page does not use', () => {
        expect(Object.keys(MESSAGES).filter((k) => !used.has(k))).toEqual([]);
    });
    it('keeps every placeholder in both languages', () => {
        const holes = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join();
        for (const [k, v] of Object.entries(MESSAGES)) {
            const e = v as {de: Text; en: Text};
            for (const s of [...texts(e.de), ...texts(e.en)]) expect(holes(s), k).toBe(holes(k));
        }
    });
    it('says "the system", never "the box", and "Script", never "Skript"', () => {
        for (const [k, v] of Object.entries(MESSAGES)) {
            const e = v as {de: Text; en: Text};
            expect(`${k} ${texts(e.de).join(' ')} ${texts(e.en).join(' ')}`).not.toMatch(/\bbox\b|skript/i);
        }
    });
    it('uses the words alarm systems share', () => {
        const de = (k: string) => (MESSAGES[k] as {de: string}).de;
        expect([de('Disarmed'), de('Perimeter'), de('Full protection'), de('Exit delay'), de('Entry delay')]).toEqual(['Unscharf', 'Hüllschutz', 'Vollschutz', 'Ausgangsverzögerung', 'Eingangsverzögerung']);
        expect([de('Areas'), de('Sensors'), de('Outputs'), de('Alarm log'), de('Acknowledge'), de('Silence siren'), de('Arm anyway'), de('bypassed'), de('Silent alarm'), de('Alarm duration')]).toEqual([
            'Bereiche', 'Melder', 'Signalgeber', 'Alarmprotokoll', 'Bestätigen', 'Sirene stummschalten', 'Trotzdem scharf schalten', 'ausgeblendet', 'Stiller Alarm', 'Alarmdauer',
        ]);
        expect(de('Ready')).toBe('Bereit');
        expect((MESSAGES['{n} sensors open'] as {de: {other: string}}).de.other).toBe('{n} Melder offen');
    });
});
