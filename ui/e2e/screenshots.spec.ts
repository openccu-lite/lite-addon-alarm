import {expect, test, type Browser} from '@playwright/test';

import {api, card, DOOR, GARAGE_DOOR, KEYPAD, quiet, REMOTE, report, restore, SEED, loaded} from './house.js';

// The guide's pictures (docs/screenshots/<language>/): taken only when they are asked for
// (scripts/screenshots.sh), in the first project, light and dark, German and English.

test.skip(!process.env.ALARM_SCREENSHOTS, 'only for scripts/screenshots.sh');
test.describe.configure({mode: 'serial'});
test.setTimeout(240_000);

const OUT = '../docs/screenshots';
const LANGS = [['de', 'de-DE'], ['en', 'en-GB']] as const;
const SCHEMES = [['', 'light'], ['-dark', 'dark']] as const;

async function shoot(browser: Browser, base: string, name: string, path: string, size: {width: number; height: number}, prepare?: (page: import('@playwright/test').Page) => Promise<void>) {
    for (const [lang, locale] of LANGS) {
        for (const [suffix, colorScheme] of SCHEMES) {
            const context = await browser.newContext({baseURL: base, locale, colorScheme, viewport: size, deviceScaleFactor: 2, reducedMotion: 'reduce'});
            const page = await context.newPage();
            await page.goto('./' + path);
            await expect(loaded(page)).toBeVisible();
            if (prepare) await prepare(page);
            await page.waitForTimeout(400);
            await page.screenshot({path: `${OUT}/${lang}/${name}${suffix}.png`});
            await context.close();
        }
    }
}

test('the guide\'s pictures', async ({browser}, info) => {
    test.skip(info.project.name !== 'desktop-light', 'once');
    const base = info.project.use.baseURL!;
    const desktop = {width: 1180, height: 700};
    await restore();
    // the house as the pictures show it: a siren in the garage too
    await api('PUT', 'areas/garage', {area: {key: 'garage', name: 'Garage', exit_delay: {perimeter: 0, full: 0}, entry_delay: 0, alarm_duration: 20, light_duration: 60, alarms_per_arming: 3, silent: false, unreachable_is_alarm: false, rpc_may_arm: false, controls_may_bypass: false, controls: [],
        sensors: [{datapoint: GARAGE_DOOR, name: 'Garagentor', kind: 'door', levels: ['perimeter', 'full'], entry_delay: false, always: false, may_be_open: false, silent: false, active: ['OPEN']}],
        outputs: [{channel: 'HmIP-RF/000B0000000004:3', name: 'Sirene Garage', type: 'siren', on: ['intrusion', 'tamper', 'panic', 'hazard'], not_when_silent: false, confirm: true, values: {}}]}});

    await shoot(browser, base, 'areas', '#/areas', {width: 1180, height: 330});
    await shoot(browser, base, 'outputs', '#/outputs/haus', {width: 1180, height: 330});
    // the house's control devices: a remote's keys, a wall button, a keypad's code
    await api('PUT', 'areas/haus', {area: {...SEED.haus, controls: [
        {datapoint: `${REMOTE}:1/PRESS_SHORT`, name: 'Fernbedienung Vollschutz', action: 'arm_full'},
        {datapoint: `${REMOTE}:2/PRESS_SHORT`, name: 'Fernbedienung Hüllschutz', action: 'arm_perimeter'},
        {datapoint: `${REMOTE}:3/PRESS_SHORT`, name: 'Fernbedienung Unscharf', action: 'disarm'},
        {datapoint: `${KEYPAD}:1/PRESS_LOCK`, name: 'Keypad Anna', action: 'arm_full'},
        {datapoint: `${KEYPAD}:2/PRESS_UNLOCK`, name: 'Keypad Anna', action: 'disarm'},
    ]}});
    await report(`${REMOTE}:3/PRESS_SHORT`, true);
    await shoot(browser, base, 'controls', '#/controls/haus', {width: 1180, height: 400});
    await api('PUT', 'areas/haus', {area: SEED.haus});

    // the garage door stands open: not ready, and the question when arming
    await report(GARAGE_DOOR, 1);
    await report('HmIP-RF/000A0000000002:0/LOW_BAT', true);
    await shoot(browser, base, 'arm-anyway', '', desktop, async (page) => {
        await card(page, 'garage').getByTestId('arm-full').click();
        await expect(page.getByTestId('arm-anyway')).toBeVisible();
    });
    await shoot(browser, base, 'sensors', '#/sensors/garage', {width: 1180, height: 330});

    // the house armed, the garage open: the dashboard as it is on a quiet day
    await api('POST', 'areas/haus/arm', {level: 'full'});
    await expect.poll(async () => (await (await fetch(`${base}api/v1/overview`)).json()).areas[1].status, {timeout: 9000}).toBe('ARMED_FULL');
    await shoot(browser, base, 'dashboard', '', desktop);
    await shoot(browser, base, 'dashboard-phone', '', {width: 390, height: 800});

    // the front door opens, nobody disarms: the alarm
    await report(DOOR, 1);
    await expect.poll(async () => (await (await fetch(`${base}api/v1/overview`)).json()).areas[1].status, {timeout: 9000}).toBe('TRIGGERED');
    await shoot(browser, base, 'dashboard-alarm', '', desktop);
    await api('POST', 'areas/haus/silence');
    await api('POST', 'areas/haus/disarm');
    await api('POST', 'areas/haus/acknowledge');
    await shoot(browser, base, 'log', '#/log', {width: 1180, height: 520});
    await restore();
    await quiet();
});
