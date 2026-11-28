import {expect, test, type Page} from '@playwright/test';

import {api, card, dev, doing, DOOR, isPhone, level, MOTION, overview, quiet, report, SIREN, SMOKE, WINDOW, writes} from './house.js';

// The dashboard: an area from arming through the countdowns to the alarm and back, arming over
// an open sensor, the view of a login that may not operate, the warnings. The house's delays are
// four seconds (e2e/seed), its alarm duration twenty.

test.beforeEach(async ({page}) => {
    await quiet();
    // the page never asks with the browser's own dialogs
    page.on('dialog', (d) => {
        throw new Error(`a browser dialog: ${d.message()}`);
    });
});
test.afterAll(quiet);

/** The boxes of a panel's parts: nothing of it may change its size with the state. */
async function boxes(page: Page, key: string) {
    return card(page, key).evaluate((el) => {
        // (within the panel: a phone's page scrolls when a button is tapped)
        const own = el.getBoundingClientRect();
        const box = (sel: string) => {
            const r = (sel ? el.querySelector(sel)! : el).getBoundingClientRect();
            return [Math.round((r.x - own.x) * 2) / 2, Math.round((r.y - own.y) * 2) / 2, Math.round(r.width * 2) / 2, Math.round(r.height * 2) / 2];
        };
        return {
            card: box(''),
            ring: box('[data-testid=ring]'),
            status: box('[data-testid=status]'),
            readiness: box('[data-testid=readiness]'),
            slot: box('[data-testid=alarm-slot]'),
            perimeter: box('[data-testid=arm-perimeter]'),
            full: box('[data-testid=arm-full]'),
            disarm: box('[data-testid=disarm]'),
        };
    });
}

test('an area from arming to the alarm and back: countdowns, silence, disarm, acknowledge', async ({page}) => {
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    await expect(haus.getByTestId('readiness')).toHaveText('Ready');
    await expect(haus).toHaveAttribute('data-tone', 'disarmed');
    const first = await boxes(page, 'haus');
    const garage = await boxes(page, 'garage');
    const same = async (what: string) => {
        expect(await boxes(page, 'haus'), `the panel's boxes ${what}`).toEqual(first);
        expect(await boxes(page, 'garage'), `the other panel's boxes ${what}`).toEqual(garage);
    };

    // arm: the exit delay counts down in the ring, the siren plays its tone
    await haus.getByTestId('arm-full').click();
    await expect(haus.getByTestId('status')).toHaveText('Exit delay');
    await expect(haus).toHaveAttribute('data-tone', 'arming');
    await expect(haus.getByTestId('countdown')).toHaveText(/^0:0[1-4]$/);
    const offset = () => haus.getByTestId('ring-value').evaluate((el) => Number(el.getAttribute('stroke-dashoffset')));
    const early = await offset();
    await same('during the exit delay');
    await expect.poll(offset).toBeGreaterThan(early + 20);
    await expect(haus.getByTestId('arm-perimeter')).toBeDisabled();
    await expect(haus.getByTestId('arm-full')).toHaveAttribute('aria-pressed', 'true');
    await expect.poll(async () => (await doing(SIREN)).doing.Acoustic).toBe('DELAYED_EXTERNALLY_ARMED');
    // (every write that switches the siren on carries its duration)
    for (const w of (await writes()).filter((x) => x.Address === '000B0000000001:3')) expect(Number(w.Values.DURATION_VALUE), JSON.stringify(w.Values)).toBeGreaterThan(0);

    // armed
    await expect(haus.getByTestId('status')).toHaveText('Full protection', {timeout: 8000});
    await expect(haus).toHaveAttribute('data-tone', 'full');
    await expect(haus.getByTestId('readiness')).toHaveText('All sensors are watched');
    await expect(haus.getByTestId('countdown')).toHaveCount(0);
    await same('armed');

    // the front door: the entry delay counts down
    await report(DOOR, 1);
    await expect(haus.getByTestId('status')).toHaveText('Entry delay');
    await expect(haus).toHaveAttribute('data-tone', 'entry');
    await expect(haus.getByTestId('countdown')).toHaveText(/^0:0[1-4]$/);
    await same('during the entry delay');

    // the alarm: red, with the sensor that raised it; the siren sounds, with a time limit
    await expect(haus.getByTestId('status')).toHaveText('Alarm', {timeout: 8000});
    await expect(haus).toHaveAttribute('data-tone', 'alarm');
    await expect(haus.getByTestId('alarm-title')).toHaveText('Alarm · Intrusion');
    await expect(haus.getByTestId('alarm-sensor')).toContainText('Haustür');
    await expect(page.getByTestId('alarm-badge')).toHaveText('1 alarm');
    await expect(page.getByTestId('latest')).toContainText('Alarm (Intrusion): Haustür');
    await expect.poll(async () => (await doing(SIREN)).doing.Acoustic).toBe('FREQUENCY_RISING');
    expect((await doing(SIREN)).doing.Forever).toBe(false);
    await same('in alarm');

    // more sensors: counted
    await report(MOTION, true);
    await expect(haus.getByTestId('alarm-sensor')).toContainText('+1 more');

    // silence: one tap, no question; the siren is off, the alarm stays noted
    await haus.getByTestId('silence').click();
    await expect(haus.getByTestId('acknowledge')).toBeVisible();
    await expect.poll(async () => (await doing(SIREN)).doing.Acoustic).toBe('');
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    await same('silenced');

    // disarm: the alarm memory stays until it is acknowledged
    await haus.getByTestId('disarm').click();
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    await expect(haus.getByTestId('alarm-title')).toHaveText('Alarm memory · Intrusion');
    await expect(page.getByTestId('alarm-badge')).toBeVisible();
    await same('with the alarm memory');
    await haus.getByTestId('acknowledge').click();
    await expect(haus.getByTestId('alarm-title')).toHaveCount(0);
    await expect(page.getByTestId('alarm-badge')).toBeHidden();
    // (the door is still open: it stands where the alarm was)
    await expect(haus.getByTestId('noted')).toContainText('Haustür');
    await same('at the end');
    // no output was ever switched on without a time limit
    expect((await doing(SIREN)).unlimited ?? []).toEqual([]);
});

test('arming over open sensors asks with exactly these sensors, and again when the list changes', async ({page}) => {
    await report(WINDOW, 1);
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('readiness')).toHaveText('Not ready: 1 sensor open');
    await expect(haus.getByTestId('noted')).toContainText('Fenster Küche');
    const before = (await overview()).log.length;

    await haus.getByTestId('arm-full').click();
    const dialog = page.getByTestId('arm-anyway');
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId('arm-anyway-list').locator('li')).toHaveText(['Fenster Kücheopen']);
    await expect(dialog).toContainText('Full protection cannot be armed');
    // "Cancel" leaves everything as it was - not even a refusal in the log
    await dialog.getByTestId('arm-anyway-no').click();
    await expect(dialog).toBeHidden();
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    expect((await overview()).log.length).toBe(before);

    // while the dialog is open the front door opens too: confirmed, nothing is armed - the
    // dialog comes again with both
    await haus.getByTestId('arm-full').click();
    await expect(dialog.getByTestId('arm-anyway-list').locator('li')).toHaveCount(1);
    await report(DOOR, 1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.sensors.filter((s) => s.active).length).toBe(2);
    await dialog.getByTestId('arm-anyway-yes').click();
    await expect(dialog.getByTestId('arm-anyway-changed')).toBeVisible();
    await expect(dialog.getByTestId('arm-anyway-list').locator('li')).toHaveText(['Haustüropen', 'Fenster Kücheopen']);
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');
    await dialog.getByTestId('arm-anyway-yes').click();
    await expect(dialog).toBeHidden();
    await expect(haus.getByTestId('status')).toHaveText('Exit delay');
    await expect(haus.getByTestId('readiness')).toContainText('Bypassed: Haustür, Fenster Küche');
    await expect(page.getByTestId('latest')).toContainText('Armed anyway - bypassed: Haustür, Fenster Küche');
    // bypassed means bypassed: armed, the open door raises nothing
    await expect(haus.getByTestId('status')).toHaveText('Full protection', {timeout: 8000});
    await report(DOOR, 0);
    await report(DOOR, 1);
    await page.waitForTimeout(600);
    await expect(haus.getByTestId('status')).toHaveText('Full protection');
});

test('a login that may not operate sees the dashboard and changes nothing', async ({page}) => {
    await level(page, 'read');
    await page.goto('./');
    await expect(page.getByTestId('read-only')).toContainText('View only');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    for (const id of ['arm-perimeter', 'arm-full', 'disarm']) await expect(haus.getByTestId(id)).toBeDisabled();
    // it follows what happens
    await report(SMOKE, 1);
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    await expect(haus.getByTestId('silence')).toBeDisabled();
    // and the addon refuses what the page does not offer
    const status = await page.evaluate(async () => (await fetch('api/v1/areas/haus/disarm', {method: 'POST', headers: {'X-CCU-Addon-Request': '1'}})).status);
    expect(status).toBe(403);
    // the other pages are views too
    await page.goto('./#/areas');
    await expect(page.getByTestId('areas-read-only')).toBeVisible();
    await expect(page.getByTestId('area-new')).toHaveCount(0);
    await expect(page.getByTestId('area-edit')).toHaveCount(0);
    await page.goto('./#/sensors/haus');
    await expect(page.getByTestId('sensor-table')).toBeVisible();
    await expect(page.getByTestId('sensor-add')).toHaveCount(0);
    await page.goto('./#/outputs/haus');
    await expect(page.getByTestId('output-table')).toBeVisible();
    await expect(page.getByTestId('output-test')).toHaveCount(0);

    // a login that operates arms and disarms, and changes no area
    await level(page, 'operate');
    await page.goto('./');
    await expect(page.getByTestId('read-only')).toHaveCount(0);
    await card(page, 'haus').getByTestId('silence').click();
    await card(page, 'haus').getByTestId('acknowledge').click();
    await expect(card(page, 'haus').getByTestId('status')).toHaveText('Disarmed');
    await card(page, 'garage').getByTestId('arm-perimeter').click();
    await expect(card(page, 'garage').getByTestId('status')).toHaveText('Perimeter');
    await page.goto('./#/areas');
    await expect(page.getByTestId('area-new')).toHaveCount(0);
});

test('a hazard alarm sounds in a disarmed area; the warnings name what is not in order', async ({page}) => {
    await page.goto('./');
    await expect(page.getByTestId('warning-count')).toHaveText('0');
    await expect(page.getByTestId('warnings')).toContainText('Everything is in order.');
    const panel = await page.getByTestId('warnings').boundingBox();

    await report('HmIP-RF/000A0000000002:0/LOW_BAT', true);
    await expect(page.getByTestId('warnings')).toContainText('Fenster Küche: battery low');
    // (one warning stands where "everything is in order" stood: the panel is as tall)
    expect((await page.getByTestId('warnings').boundingBox())!.height).toBe(panel!.height);
    await report('HmIP-RF/000A0000000003:0/UNREACH', true);
    await expect(page.getByTestId('warnings')).toContainText('Bewegung Flur is unreachable');
    await expect(card(page, 'haus').getByTestId('readiness')).toHaveText('Not ready: 1 sensor not in order');
    await expect(page.getByTestId('warning-count')).toHaveText('2');

    // the siren refuses its commands: a smoke alarm shows on the page, and that the siren failed
    await dev('fail', {channel: SIREN, fault: 'no answer'});
    await report(SMOKE, 1);
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    await expect(haus.getByTestId('alarm-title')).toHaveText('Alarm · Hazard');
    await expect(haus.getByTestId('alarm-sensor')).toContainText('Rauchmelder Flur');
    await expect(page.getByTestId('warnings')).toContainText('Sirene Flur: the last command failed');
    await dev('fail', {channel: SIREN, fault: ''});
    await haus.getByTestId('disarm').click();
    await haus.getByTestId('acknowledge').click();

    // an interface process stops: its sensors are not watched, the area is not ready
    await dev('interface', {name: 'HmIP-RF', running: false});
    await expect(page.getByTestId('warnings')).toContainText('The interface HmIP-RF is not connected');
    await expect(haus.getByTestId('readiness')).toContainText('Not ready');
    await dev('interface', {name: 'HmIP-RF', running: true});
    await expect(page.getByTestId('warnings')).not.toContainText('The interface HmIP-RF is not connected');
});

test('the dashboard in German, in the dark, at a phone\'s width and with less motion', async ({browser}, info) => {
    const context = await browser.newContext({...info.project.use, locale: 'de-DE', reducedMotion: 'reduce', baseURL: info.project.use.baseURL});
    const page = await context.newPage();
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Unscharf');
    await expect(haus.getByTestId('readiness')).toHaveText('Bereit');
    await expect(haus.getByTestId('arm-perimeter')).toHaveText('Hüllschutz');
    await expect(haus.getByTestId('arm-full')).toHaveText('Vollschutz');
    await expect(page.getByRole('tab')).toHaveText(['Übersicht', 'Bereiche', 'Melder', 'Signalgeber', 'Alarmprotokoll']);
    await expect(page.locator('html')).toHaveAttribute('lang', 'de');

    // dark is dark and light is light, and a state's colour is read on both
    const colours = await page.evaluate(() => {
        const lum = (c: string) => {
            const [r, g, b] = c.match(/[\d.]+/g)!.map(Number);
            return (0.2126 * r! + 0.7152 * g! + 0.0722 * b!) / 255;
        };
        const cardEl = document.querySelector('[data-testid=area-haus]')!;
        return {page: lum(getComputedStyle(document.querySelector('[data-testid=page-dashboard]')!).backgroundColor), word: lum(getComputedStyle(cardEl.querySelector('[data-testid=status]')!).color), text: lum(getComputedStyle(cardEl).color)};
    });
    if (info.project.name.endsWith('dark')) {
        expect(colours.page).toBeLessThan(0.15);
        expect(colours.text).toBeGreaterThan(0.6);
        expect(colours.word).toBeGreaterThan(0.45);
    } else {
        expect(colours.page).toBeGreaterThan(0.9);
        expect(colours.text).toBeLessThan(0.35);
        expect(colours.word).toBeLessThan(0.55);
    }

    // nothing reaches out of the window, and the buttons are large enough for a finger
    const fit = await page.evaluate(() => ({page: document.documentElement.scrollWidth, window: document.documentElement.clientWidth}));
    expect(fit.page).toBe(fit.window);
    for (const id of ['arm-perimeter', 'arm-full', 'disarm']) {
        const b = (await haus.getByTestId(id).boundingBox())!;
        expect(b.height).toBeGreaterThanOrEqual(44);
        expect(b.width).toBeGreaterThanOrEqual(isPhone(info.project.name) ? 90 : 100);
    }
    if (isPhone(info.project.name)) {
        const c = (await haus.boundingBox())!;
        expect(c.x).toBeGreaterThanOrEqual(0);
        expect(c.x + c.width).toBeLessThanOrEqual(390);
    }

    // with less motion nothing pulses or glides: the ring steps
    await haus.getByTestId('arm-full').click();
    await expect(haus.getByTestId('status')).toHaveText('Ausgangsverzögerung');
    expect(await haus.getByTestId('ring-value').evaluate((el) => getComputedStyle(el).transitionDuration)).toMatch(/^0s/);
    // the long word is read whole
    const word = await haus.getByTestId('status').evaluate((el) => ({scroll: el.scrollWidth, client: el.clientWidth}));
    expect(word.scroll).toBeLessThanOrEqual(word.client);
    await api('POST', 'areas/haus/disarm');
    await expect(haus.getByTestId('status')).toHaveText('Unscharf');
    await context.close();
});
