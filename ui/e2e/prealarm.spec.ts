import {expect, test} from '@playwright/test';

import {api, BASE, card, doing, GARDEN, LAMP, overview, PLAYER, PREALARM, report, restore, SEED, writes} from './house.js';

// The pre-alarm: a camera's webhook and the garden's motion detector, the outputs that are on at
// a pre-alarm, the escalation to an alarm, the area's settings for it - and the MP3 player as an
// output.

test.beforeEach(restore);
test.afterAll(restore);

const HOOK = BASE.replace('/addons/alarm/', '/hooks/alarm/');
const TOKEN = 'e2eTokenForTheDrivewayCamera0123456789ab';
const CAMERA = 'Webhook/kamera-einfahrt:1/MOTION';

/** A camera calls its webhook: from the loopback, or - through the web server - from an address it says. */
const call = (token: string, from?: string, method = 'POST') =>
    fetch(HOOK + token, {method, headers: from ? {'X-Forwarded-For': from} : {}, body: method === 'GET' ? undefined : '{"type":"person"}'});

test('the area\'s pre-alarm settings are saved, and checked', async ({page}) => {
    await page.goto('./#/areas');
    await page.getByTestId('area-row-haus').getByTestId('area-edit').click();
    const dialog = page.getByTestId('area-dialog');
    await expect(dialog.getByTestId('area-pre-duration')).toHaveValue('300');
    // the window and the time of one sensor are for the escalation only
    await expect(dialog.getByTestId('area-pre-window')).toBeDisabled();
    await dialog.getByTestId('area-pre-escalate').check();
    await expect(dialog.getByTestId('area-pre-window')).toBeEnabled();
    await dialog.getByTestId('area-pre-duration').fill('5');
    await dialog.getByTestId('area-save').click();
    await expect(dialog.getByTestId('area-pre-duration-error')).toHaveText('A whole number from 10 to 1800.');
    await dialog.getByTestId('area-pre-duration').fill('120');
    await dialog.getByTestId('area-pre-window').fill('60');
    await dialog.getByTestId('area-pre-sustain').fill('0');
    await dialog.getByTestId('area-save').click();
    await expect(dialog).toBeHidden();
    expect((await overview()).areas.find((a) => a.key === 'haus')!.config.prealarm).toEqual({duration: 120, cooldown: 300, escalate: true, window: 60, sustain: 0});
});

test('a camera is a webhook sensor: its address, a new token, the list of addresses', async ({page, context}, info) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await page.goto('./#/sensors/haus');
    await page.getByTestId('sensor-add-camera').click();
    const dialog = page.getByTestId('sensor-dialog');
    // the address is outside the login, and the dialog says so
    await expect(dialog.getByTestId('hook-notice')).toContainText('without the system\'s login');
    const first = await dialog.getByTestId('sensor-url').inputValue();
    expect(first).toMatch(/^http:\/\/127\.0\.0\.1:18311\/hooks\/alarm\/[A-Za-z0-9_-]{40}$/);
    // a name is needed
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog.getByTestId('sensor-name-error')).toHaveText('A name is needed.');
    await dialog.getByTestId('sensor-name').fill('Kamera Einfahrt');
    // the copy button, and the hint's place that keeps its size
    const hint = (await dialog.getByTestId('sensor-copied').boundingBox())!;
    if (!info.project.name.startsWith('phone')) {
        await dialog.getByTestId('sensor-copy').click();
        await expect(dialog.getByTestId('sensor-copied')).toHaveText('Copied.');
        expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(first);
    }
    await dialog.getByTestId('sensor-renew').click();
    await expect(dialog.getByTestId('sensor-copied')).toContainText('A new token');
    expect((await dialog.getByTestId('sensor-copied').boundingBox())!.height).toBe(hint.height);
    const url = await dialog.getByTestId('sensor-url').inputValue();
    expect(url).not.toBe(first);
    // the list of addresses: what is no address is refused before the save
    await dialog.getByTestId('sensor-allow').fill('192.168.1.20\ncamera');
    await expect(dialog.getByTestId('sensor-allow-error')).toHaveText('Not an address or a range: camera');
    await dialog.getByTestId('sensor-allow').fill('192.168.1.20\n10.0.0.0/8');
    await expect(dialog.getByTestId('sensor-allow-error')).toHaveText('');
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog).toBeHidden();

    const row = page.getByTestId(`sensor-${CAMERA}`);
    await expect(row).toContainText('Kamera Einfahrt');
    await expect(row).toContainText('Outdoor (pre-alarm)');
    const token = url.split('/').pop()!;
    expect((await overview()).areas.find((a) => a.key === 'haus')!.config.sensors).toContainEqual(expect.objectContaining({datapoint: CAMERA, kind: 'outdoor', token, allow: ['192.168.1.20', '10.0.0.0/8']}));

    // the webhook: a call from an address of the list is taken - the walk test shows it -, one
    // from another address is refused, a token that is none is not found
    expect((await call(token, '10.1.2.3')).status).toBe(200);
    await expect(row.getByTestId('sensor-last')).not.toHaveText('–');
    expect((await call(token, '172.16.0.9')).status).toBe(403);
    expect((await call(token)).status).toBe(403);
    expect((await call(token.slice(0, 39) + (token.endsWith('x') ? 'y' : 'x'), '10.1.2.3')).status).toBe(404);
    expect((await call(token, '10.1.2.3', 'DELETE')).status).toBe(405);

    // editing it keeps its token; the dialog is the camera's
    await row.getByTestId('sensor-edit').click();
    await expect(dialog.getByTestId('sensor-url')).toHaveValue(url);
    await expect(dialog.getByTestId('sensor-allow')).toHaveValue('192.168.1.20\n10.0.0.0/8');
    await expect(dialog.getByTestId('sensor-kind')).toHaveCount(0);
    await dialog.getByTestId('sensor-cancel').click();
});

test('an outdoor motion detector has no levels', async ({page}) => {
    await page.goto('./#/sensors/haus');
    await page.getByTestId('sensor-add').click();
    await page.getByTestId('sensor-picker').getByTestId('pick-HmIP-RF/000A0000000013:1').click();
    const dialog = page.getByTestId('sensor-dialog');
    await dialog.getByTestId('sensor-kind').selectOption('outdoor');
    await expect(dialog.getByTestId('sensor-full')).toBeDisabled();
    await expect(dialog.getByTestId('sensor-full')).not.toBeChecked();
    await expect(dialog.getByTestId('sensor-entry')).toBeDisabled();
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog).toBeHidden();
    expect((await overview()).areas.find((a) => a.key === 'haus')!.config.sensors).toContainEqual(expect.objectContaining({datapoint: GARDEN, kind: 'outdoor', levels: []}));
});

test('an MP3 player is an output with its sound, volume and duration', async ({page}) => {
    await page.goto('./#/outputs/garage');
    await page.getByTestId('output-add').click();
    await page.getByTestId('output-picker').getByTestId(`pick-${PLAYER}`).click();
    const dialog = page.getByTestId('output-dialog');
    await expect(dialog.getByTestId('output-type')).toHaveValue('player');
    await expect(dialog.getByTestId('output-not-silent')).toHaveCount(0);
    await dialog.getByTestId('output-sound').fill('254');
    await expect(dialog.getByTestId('output-save')).toBeDisabled();
    await dialog.getByTestId('output-sound').fill('3');
    await dialog.getByTestId('output-volume').fill('70');
    await dialog.getByTestId('output-duration').fill('20');
    // at a pre-alarm a player sounds no longer than the alarm duration: the garage's pre-alarm is longer
    await dialog.getByTestId('output-prealarm').check();
    await expect(dialog.getByTestId('output-prealarm-error')).toContainText('Shorten the pre-alarm');
    await expect(dialog.getByTestId('output-save')).toBeDisabled();
    await dialog.getByTestId('output-prealarm').uncheck();
    await dialog.getByTestId('output-save').click();
    await expect(dialog).toBeHidden();
    const row = page.getByTestId(`output-${PLAYER}`);
    await expect(row).toContainText('MP3 player');
    expect((await overview()).areas.find((a) => a.key === 'garage')!.config.outputs).toMatchObject([{channel: PLAYER, type: 'player', on: ['intrusion', 'panic'], prealarm: false, values: {SOUNDFILE: 3, LEVEL: 0.7, DURATION_VALUE: 20}}]);

    // Test: the player plays its file for five seconds, never endless
    const before = (await writes()).length;
    await row.getByTestId('output-test').click();
    await expect.poll(async () => (await doing(PLAYER)).doing.Acoustic).toBe('SOUNDFILE_003');
    const sent = (await writes()).slice(before).filter((w) => w.Address === '000B0000000005:2' && Number(w.Values.LEVEL) > 0);
    expect(sent).toHaveLength(1);
    expect(Number(sent[0]!.Values.DURATION_VALUE)).toBeLessThanOrEqual(5);
    expect(Number(sent[0]!.Values.REPETITIONS)).toBe(14);
    expect((await doing(PLAYER)).doing.Forever).toBe(false);
    await expect.poll(async () => (await doing(PLAYER)).doing.Acoustic, {timeout: 10_000}).toBe('');
});

test('armed at full protection, the camera is a pre-alarm and two outdoor sensors are an alarm', async ({page}, info) => {
    // (the outdoor sensors count a minute after the arming: one project waits for it)
    test.skip(info.project.name !== 'desktop-light', 'the minute after the arming is waited for once');
    test.setTimeout(150_000);
    const haus = {
        ...SEED.haus,
        exit_delay: {perimeter: 0, full: 0},
        prealarm: {...PREALARM, duration: 15, escalate: true, window: 120, sustain: 0},
        sensors: [
            ...(SEED.haus!.sensors as object[]),
            {datapoint: GARDEN, name: 'Bewegung Garten', kind: 'outdoor', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: []},
            {datapoint: CAMERA, name: 'Kamera Einfahrt', kind: 'outdoor', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: [], token: TOKEN, allow: []},
        ],
        outputs: (SEED.haus!.outputs as {channel: string}[]).map((o) => (o.channel === LAMP ? {...o, prealarm: true} : o)),
    };
    expect((await api('PUT', 'areas/haus', {area: haus})).ok).toBe(true);
    // disarmed, a call is noted (the walk test) and nothing more
    expect((await call(TOKEN)).status).toBe(200);
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');
    expect((await api('POST', 'areas/haus/arm', {level: 'full'})).ok).toBe(true);
    await page.goto('./');
    const c = card(page, 'haus');
    await expect(c.getByTestId('status')).toHaveText('Full protection');
    const slot = (await c.getByTestId('alarm-slot').boundingBox())!;
    // within the minute after the arming the camera does not count
    expect((await call(TOKEN)).status).toBe(200);
    await page.waitForTimeout(1500);
    await expect(c.getByTestId('prealarm')).toHaveCount(0);
    await page.waitForTimeout(61_000);

    // the camera: a pre-alarm - the hall light on, the siren silent, the card's slot the same size
    expect((await call(TOKEN)).status).toBe(200);
    await expect(c.getByTestId('prealarm-title')).toHaveText('Pre-alarm');
    await expect(c.getByTestId('prealarm-sensor')).toContainText('Kamera Einfahrt');
    expect((await c.getByTestId('alarm-slot').boundingBox())!.height).toBe(slot.height);
    await expect.poll(async () => (await doing(LAMP)).doing.On).toBe(true);
    expect((await doing(LAMP)).doing.Forever).toBe(false);
    expect((await doing('HmIP-RF/000B0000000001:3')).doing.Acoustic).toBe('');
    await expect(c.getByTestId('status')).toHaveText('Full protection');

    // the garden's detector within the window: the pre-alarm becomes an alarm with siren
    await report(GARDEN, true);
    await expect(c.getByTestId('status')).toHaveText('Alarm');
    await expect(c.getByTestId('alarm-sensor')).toContainText('Bewegung Garten');
    await expect.poll(async () => (await doing('HmIP-RF/000B0000000001:3')).doing.Acoustic).not.toBe('');
    await report(GARDEN, false);

    // the log says it
    await page.goto('./#/log');
    await expect(page.getByTestId('log')).toContainText('Pre-alarm: Kamera Einfahrt');
    await expect(page.getByTestId('log')).toContainText('The pre-alarm becomes an alarm: Bewegung Garten (a second outdoor sensor within 2min)');
});
