import {expect, type FrameLocator, type Locator, type Page} from '@playwright/test';

// The house the specs share: the daemon with the areas of e2e/seed against the fake system
// (cmd/fakesystem), whose /dev/ routes let a test be the house - a door opens, a battery runs
// low - and read what the outputs were sent.

export const SYSTEM = 'http://127.0.0.1:18091';
export const BASE = 'http://127.0.0.1:18311/addons/alarm/';

export const DOOR = 'HmIP-RF/000A0000000001:1/STATE';
export const WINDOW = 'HmIP-RF/000A0000000002:1/STATE';
export const MOTION = 'HmIP-RF/000A0000000003:1/MOTION';
export const SMOKE = 'HmIP-RF/000A0000000005:1/SMOKE_DETECTOR_ALARM_STATUS';
export const GARAGE_DOOR = 'HmIP-RF/000A0000000008:1/STATE';
export const SIREN = 'HmIP-RF/000B0000000001:3';
export const LAMP = 'HmIP-RF/000B0000000002:3';
// outdoors: the garden's motion detector; and an MP3 player's first sound channel
export const GARDEN = 'HmIP-RF/000A0000000013:1/MOTION';
export const PLAYER = 'HmIP-RF/000B0000000005:2';
// the control devices of the house: a remote with four keys, a keypad, a classic wall button
export const REMOTE = 'HmIP-RF/000A0000000010';
export const KEYPAD = 'HmIP-RF/000A0000000011';
export const WALL_BUTTON = 'BidCos-RF/OEQ0000012';
/** A key of a control device is pressed. */
export const press = (datapoint: string) => report(datapoint, true);

/** A device reports a value. */
export async function report(datapoint: string, value: unknown, system = SYSTEM) {
    const res = await fetch(`${system}/dev/report`, {method: 'POST', body: JSON.stringify({datapoint, value})});
    expect(res.ok).toBe(true);
}

export async function dev(path: string, body: unknown, system = SYSTEM) {
    const res = await fetch(`${system}/dev/${path}`, {method: 'POST', body: JSON.stringify(body)});
    expect(res.ok).toBe(true);
}

export interface Write {
    Interface: string;
    Address: string;
    Values: Record<string, unknown>;
    Fault: string;
}

/** Every write the outputs were sent so far. */
export async function writes(system = SYSTEM): Promise<Write[]> {
    return (await (await fetch(`${system}/dev/writes`)).json()) as Write[];
}

/** What an output does right now. */
export async function doing(channel: string, system = SYSTEM): Promise<{doing: {Acoustic: string; Optical: string; On: boolean; Forever: boolean}; unlimited: string[] | null}> {
    return (await (await fetch(`${system}/dev/doing?channel=${encodeURIComponent(channel)}`)).json()) as never;
}

/** A call of the page's API, as an administrator. */
export async function api(method: string, path: string, body?: unknown, base = BASE) {
    return fetch(`${base}api/v1/${path}`, {
        method,
        headers: {'X-CCU-Addon-Request': '1', 'Content-Type': 'application/json'},
        body: body === undefined ? undefined : JSON.stringify(body),
    });
}

export async function overview(base = BASE) {
    return (await (await fetch(`${base}api/v1/overview`)).json()) as {areas: {key: string; status: string; alarm: unknown; config: Record<string, unknown>; sensors: {datapoint: string; active: boolean; known: boolean}[]; controls: {datapoint: string; last_press?: string}[]}[]; log: {event: string; area: string}[]};
}

/** Puts the house right: everything closed and in order, every area disarmed and acknowledged, the areas' files as the seed has them. */
export async function quiet() {
    await dev('interface', {name: 'HmIP-RF', running: true});
    await dev('fail', {channel: SIREN, fault: ''});
    for (const [dp, v] of [[DOOR, 0], [WINDOW, 0], [MOTION, false], [SMOKE, 0], [GARAGE_DOOR, 0], [GARDEN, false], ['HmIP-RF/000A0000000002:0/LOW_BAT', false], ['HmIP-RF/000A0000000003:0/UNREACH', false], ['HmIP-RF/000A0000000001:0/SABOTAGE', false]] as const) {
        await report(dp, v);
    }
    for (const key of ['haus', 'garage']) {
        await api('POST', `areas/${key}/disarm`);
        await api('POST', `areas/${key}/acknowledge`);
    }
    await expect
        .poll(async () => {
            const o = await overview();
            return o.areas.every((a) => a.status === 'DISARMED' && a.alarm === null && a.sensors.every((s) => s.known && !s.active));
        })
        .toBe(true);
}

// The navigation is the panel at the side or the bar on top (src/nav.ts); what a test needs of it
// is the same in both.

/** A place of the navigation: the panel's entry or the bar's tab. */
export const place = (page: Page | FrameLocator, id: string): Locator => page.locator(`[data-nav="${id}"], #tab-${id}`);

/** What an entry of the navigation says: its text, or - folded to its icon - its name. */
const said = (entry: Locator) => entry.evaluate((el) => el.getAttribute('aria-label') ?? (el.textContent ?? '').replace(/\s+/g, ' ').trim());

/** The names of the places, in order. */
export async function placeNames(page: Page): Promise<string[]> {
    const all = await page.locator('[data-nav], [role=tab]').all();
    return Promise.all(all.map(said));
}

/** Holds a place to its name. */
export async function expectPlace(page: Page, id: string, name: string) {
    await expect.poll(() => said(place(page, id))).toBe(name);
}

/** Holds the count of open alarms to what it says ("1 alarm"). */
export async function expectAlarms(page: Page, text: string) {
    await expect.poll(async () => ((await alarmCount(page).count()) ? said(alarmCount(page)) : '')).toContain(text);
}

/** The count of alarms that are not acknowledged: the panel's entry (there only while one is), or the bar's badge (hidden while none is). */
export const alarmCount = (page: Page): Locator => page.locator('[data-action=alarms], [data-testid=alarm-badge]');

/** The page once it has the addon's answer. */
export const loaded = (page: Page): Locator => page.locator('main[data-loaded]');

/** The bar on top instead of the panel at the side, for this test's pages. */
export async function withHeader(page: Page) {
    await page.addInitScript(() => localStorage.setItem('alarm.nav', 'header'));
}

/** An area's panel on the dashboard. */
export const card = (page: Page, key: string): Locator => page.getByTestId(`area-${key}`);

/** The request's level on the page that is served without the session check: read, operate or administer. */
export async function level(page: Page, value: 'read' | 'operate' | 'administer') {
    await page.context().addCookies([{name: 'alarm-dev-level', value, url: BASE}]);
}

export const isPhone = (project: string) => project.startsWith('phone');

/** The pre-alarm's settings of the seed's areas: the defaults. */
export const PREALARM = {duration: 300, cooldown: 300, escalate: false, window: 120, sustain: 180};

/** The areas' files as e2e/seed has them: what a spec that changes them puts back. */
export const SEED: Record<string, Record<string, unknown>> = {
    haus: {
        key: 'haus', name: 'Haus', exit_delay: {perimeter: 0, full: 4}, entry_delay: 4, alarm_duration: 20, light_duration: 60, alarms_per_arming: 3,
        silent: false, unreachable_is_alarm: false, rpc_may_arm: false, controls_may_bypass: false, prealarm: PREALARM,
        sensors: [
            {datapoint: DOOR, name: 'Haustür', kind: 'door', levels: ['perimeter', 'full'], entry_delay: true, always: false, may_be_open: false, silent: false, active: ['OPEN']},
            {datapoint: WINDOW, name: 'Fenster Küche', kind: 'window', levels: ['perimeter', 'full'], entry_delay: false, always: false, may_be_open: false, silent: false, active: ['OPEN']},
            {datapoint: MOTION, name: 'Bewegung Flur', kind: 'motion', levels: ['full'], entry_delay: false, always: false, may_be_open: false, silent: false, active: []},
            {datapoint: SMOKE, name: 'Rauchmelder Flur', kind: 'hazard', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: ['PRIMARY_ALARM', 'SECONDARY_ALARM']},
        ],
        outputs: [
            {channel: SIREN, name: 'Sirene Flur', type: 'siren', on: ['intrusion', 'tamper', 'panic', 'hazard'], not_when_silent: false, confirm: true, prealarm: false, values: {}},
            {channel: LAMP, name: 'Flurlicht', type: 'light', on: ['intrusion', 'panic'], not_when_silent: false, confirm: false, prealarm: false, values: {}},
        ],
        controls: [],
    },
    garage: {
        key: 'garage', name: 'Garage', exit_delay: {perimeter: 0, full: 0}, entry_delay: 0, alarm_duration: 20, light_duration: 60, alarms_per_arming: 3,
        silent: false, unreachable_is_alarm: false, rpc_may_arm: false, controls_may_bypass: false, prealarm: PREALARM,
        sensors: [{datapoint: GARAGE_DOOR, name: 'Garagentor', kind: 'door', levels: ['perimeter', 'full'], entry_delay: false, always: false, may_be_open: false, silent: false, active: ['OPEN']}],
        outputs: [],
        controls: [],
    },
};

/** Puts the areas' files back: the seed's two as they were, and no other. */
export async function restore() {
    await quiet();
    const o = await overview();
    for (const a of o.areas) {
        if (!(a.key in SEED)) {
            await api('POST', `areas/${a.key}/disarm`);
            expect((await api('DELETE', `areas/${a.key}`)).ok).toBe(true);
        }
    }
    for (const key of Object.keys(SEED)) expect((await api('PUT', `areas/${key}`, {area: SEED[key]})).ok, `restoring ${key}`).toBe(true);
}
