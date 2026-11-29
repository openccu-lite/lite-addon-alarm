import {expect, test} from '@playwright/test';

import {api, card, expectPlace, KEYPAD, level, overview, place, press, REMOTE, report, restore, SEED, WALL_BUTTON, WINDOW} from './house.js';

// The control devices of an area: keys of a remote and a wall button and a keypad's codes,
// picked from the system's devices, each with what its press does - and then pressed: the area
// is armed and disarmed by them while its switch for the system's interface is off, and the log
// names them.

test.beforeEach(restore);
test.afterAll(restore);

const KEY1 = `${REMOTE}:1/PRESS_SHORT`;
const KEY3 = `${REMOTE}:3/PRESS_SHORT`;
const KEY4 = `${REMOTE}:4/PRESS_SHORT`;
const LOCK1 = `${KEYPAD}:1/PRESS_LOCK`;
const UNLOCK1 = `${KEYPAD}:2/PRESS_UNLOCK`;

const controlsOf = async (key: string) => (await overview()).areas.find((a) => a.key === key)!.config.controls as {datapoint: string; name: string; action: string}[];

test('the page has a place for the control devices, beside the sensors and the outputs', async ({page}) => {
    await page.goto('./');
    await expectPlace(page, 'controls', 'Control devices');
    await place(page, 'controls').click();
    await expect(page).toHaveURL(/#\/controls\/garage$/);
    await expect(page.getByTestId('controls')).toContainText('Control devices');
    await expect(page.getByTestId('controls-none')).toHaveText('This area has no control device yet.');
    // the ?-link leads to the guide's section
    await expect(page.getByTestId('controls').locator('.alm-section-head a[href$="#controls"]')).toHaveCount(1);
    // a reload stays, and the other area is one click away
    await page.reload();
    await expect(page.getByTestId('controls')).toBeVisible();
    await page.getByTestId('area-switch').getByRole('tab', {name: 'Haus'}).click();
    await expect(page).toHaveURL(/#\/controls\/haus$/);
});

test('a key is picked and set up, arms and disarms the area, is changed and removed', async ({page}) => {
    // (the area's switch for the system's interface is off: a control device does not need it)
    expect((await overview()).areas.find((a) => a.key === 'haus')!.config).toMatchObject({rpc_may_arm: false});
    await page.goto('./#/controls/haus');
    await page.getByTestId('control-add').click();
    const picker = page.getByTestId('control-picker');
    await expect(picker).toBeVisible();
    // the keys of the system's devices, with their names; a keypad's codes; no contact, no siren
    await expect(picker.getByTestId(`pick-${KEY1}`)).toContainText('Fernbedienung Vollschutz');
    await expect(picker.getByTestId(`pick-${WALL_BUTTON}:1/PRESS_SHORT`)).toContainText('Wandtaster Garage oben');
    await expect(picker.getByTestId(`pick-${LOCK1}`)).toContainText('Keypad Haustür, code 1');
    await expect(picker.getByTestId(`pick-${LOCK1}`)).toContainText('lock and unlock');
    await expect(picker.getByTestId(`pick-${KEYPAD}:3/PRESS_LOCK`)).toContainText('code 2');
    await expect(picker.getByTestId(`pick-${UNLOCK1}`)).toHaveCount(0);
    await expect(picker.locator('[data-testid^="pick-HmIP-RF/000A0000000001"]')).toHaveCount(0);
    await expect(picker.locator('[data-testid^="pick-HmIP-RF/000B0000000001"]')).toHaveCount(0);
    await picker.getByTestId('picker-search').fill('nothing like this');
    await expect(picker.getByTestId('picker-none')).toHaveText('No key and no keypad matches.');
    await picker.getByTestId('picker-search').fill('fernbedienung voll');
    await expect(picker.locator('.alm-picker-item')).toHaveCount(1);
    await picker.getByTestId(`pick-${KEY1}`).click();

    const dialog = page.getByTestId('control-dialog');
    await expect(dialog.getByTestId('control-ref')).toHaveText(KEY1);
    await expect(dialog.getByTestId('control-name')).toHaveValue('Fernbedienung Vollschutz');
    // a key does whatever is chosen: the four actions
    await expect(dialog.getByTestId('control-action-select').locator('option')).toHaveText(['Full protection', 'Perimeter', 'Disarm', 'Panic']);
    await expect(dialog.getByTestId('control-action-select')).toHaveValue('arm_full');
    await expect(dialog.locator('a[href$="#controls"]')).toHaveCount(1);
    await dialog.getByTestId('control-save').click();
    await expect(dialog).toBeHidden();

    const row = page.getByTestId(`control-${KEY1}`);
    await expect(row).toContainText('Fernbedienung Vollschutz');
    await expect(row.getByTestId('control-action')).toHaveText('Full protection');
    await expect(row.getByTestId('control-state')).toHaveText('ready');
    await expect(row.getByTestId('control-last')).toHaveText('–');
    expect(await controlsOf('haus')).toEqual([{datapoint: KEY1, name: 'Fernbedienung Vollschutz', action: 'arm_full'}]);

    // a second key that disarms, through the picker: the first cannot be picked again
    await page.getByTestId('control-add').click();
    await expect(picker.getByTestId(`pick-${KEY1}`)).toBeDisabled();
    await expect(picker.getByTestId(`pick-${KEY1}`)).toContainText('is a control device of this area');
    await picker.getByTestId(`pick-${KEY3}`).click();
    await dialog.getByTestId('control-action-select').selectOption('disarm');
    await dialog.getByTestId('control-save').click();
    await expect(dialog).toBeHidden();
    await expect(page.getByTestId(`control-${KEY3}`).getByTestId('control-action')).toHaveText('Disarm');

    // the key is pressed: the column says when, the area arms (exit delay, then full protection)
    const pill = (await row.getByTestId('control-state').boundingBox())!;
    await press(KEY1);
    await expect(row.getByTestId('control-last')).toHaveText(/^\d+ s ago$/);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status).toMatch(/ARMING|ARMED_FULL/);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status, {timeout: 9000}).toBe('ARMED_FULL');
    // what the device reports about itself shows, and the pill keeps its box
    await report(`${REMOTE}:0/UNREACH`, true);
    await report(`${REMOTE}:0/LOW_BAT`, true);
    await expect(row.getByTestId('control-state')).toHaveText('unreachable');
    await expect(row.getByTestId('control-battery')).toHaveClass(/alm-flag-on/);
    expect((await row.getByTestId('control-state').boundingBox())!.width).toBe(pill.width);
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('ARMED_FULL');
    await report(`${REMOTE}:0/UNREACH`, false);
    await report(`${REMOTE}:0/LOW_BAT`, false);
    await expect(row.getByTestId('control-state')).toHaveText('ready');
    // the other key disarms
    await press(KEY3);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');

    // the log names the keys
    await page.goto('./#/log/haus');
    const list = page.getByTestId('log-list');
    await expect(list.locator('.hmm-tr', {hasText: 'Exit delay started'}).first().getByTestId('log-who')).toHaveText('control device Fernbedienung Vollschutz');
    await expect(list.locator('.hmm-tr', {hasText: 'Disarmed'}).first().getByTestId('log-who')).toHaveText('control device Fernbedienung Unscharf');

    // changed: another name, another action
    await page.goto('./#/controls/haus');
    await row.getByTestId('control-edit').click();
    await expect(dialog.getByTestId('control-name')).toHaveValue('Fernbedienung Vollschutz');
    await expect(dialog.getByTestId('control-action-select')).toHaveValue('arm_full');
    await dialog.getByTestId('control-name').fill('Taste oben');
    await dialog.getByTestId('control-action-select').selectOption('arm_perimeter');
    await dialog.getByTestId('control-save').click();
    await expect(dialog).toBeHidden();
    await expect(row).toContainText('Taste oben');
    await expect(row.getByTestId('control-action')).toHaveText('Perimeter');
    await press(KEY1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('ARMED_PERIMETER');
    await press(KEY3);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');

    // removed, after a question: its press does nothing any more
    await row.getByTestId('control-delete').click();
    await expect(page.getByTestId('control-remove')).toContainText('Taste oben no longer arms or disarms this area.');
    await page.getByTestId('control-remove-yes').click();
    await expect(row).toHaveCount(0);
    expect(await controlsOf('haus')).toHaveLength(1);
    await press(KEY1);
    await press(KEY3);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.controls[0]!.last_press).toBeTruthy();
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');
});

test('a keypad\'s code: its lock arms at the level chosen, its unlock disarms', async ({page}) => {
    await page.goto('./#/controls/garage');
    await page.getByTestId('control-add').click();
    const picker = page.getByTestId('control-picker');
    await picker.getByTestId('picker-search').fill('keypad');
    await picker.getByTestId(`pick-${LOCK1}`).click();
    const dialog = page.getByTestId('control-dialog');
    // both datapoints of the code; the level the lock arms at is all there is to choose
    await expect(dialog.getByTestId('control-ref')).toHaveText([LOCK1, UNLOCK1]);
    await expect(dialog.getByTestId('control-action-select').locator('option')).toHaveText(['Full protection', 'Perimeter']);
    await expect(dialog.getByTestId('control-hint')).toContainText('The keypad checks the code itself.');
    await expect(dialog.locator('a[href$="#keypad"]')).toHaveCount(1);
    await dialog.getByTestId('control-name').fill('Keypad Anna');
    await dialog.getByTestId('control-action-select').selectOption('arm_perimeter');
    await dialog.getByTestId('control-save').click();
    await expect(dialog).toBeHidden();
    expect(await controlsOf('garage')).toEqual([
        {datapoint: LOCK1, name: 'Keypad Anna', action: 'arm_perimeter'},
        {datapoint: UNLOCK1, name: 'Keypad Anna', action: 'disarm'},
    ]);
    await expect(page.getByTestId(`control-${LOCK1}`).getByTestId('control-action')).toHaveText('Perimeter');
    await expect(page.getByTestId(`control-${UNLOCK1}`).getByTestId('control-action')).toHaveText('Disarm');
    // the code is in the picker as taken now
    await page.getByTestId('control-add').click();
    await expect(picker.getByTestId(`pick-${LOCK1}`)).toBeDisabled();
    await picker.getByRole('button', {name: 'Cancel'}).click();
    // a code's unlock can only disarm: the form offers nothing else
    await page.getByTestId(`control-${UNLOCK1}`).getByTestId('control-edit').click();
    await expect(dialog.getByTestId('control-action-select')).toBeDisabled();
    await expect(dialog.getByTestId('control-action-select')).toHaveValue('disarm');
    await dialog.getByTestId('control-cancel').click();

    // locked with the code: armed at perimeter; unlocked: disarmed
    await press(LOCK1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'garage')!.status).toBe('ARMED_PERIMETER');
    await press(UNLOCK1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'garage')!.status).toBe('DISARMED');
    await page.goto('./#/log/garage');
    await expect(page.getByTestId('log-list').locator('.hmm-tr', {hasText: 'Armed: Perimeter'}).first().getByTestId('log-who')).toHaveText('control device Keypad Anna');
});

test('a panic key, an open window, and a key that is a sensor already', async ({page}) => {
    await api('PUT', 'areas/haus', {area: {...SEED.haus, controls: [
        {datapoint: KEY1, name: 'Fernbedienung Vollschutz', action: 'arm_full'},
        {datapoint: KEY3, name: 'Fernbedienung Unscharf', action: 'disarm'},
        {datapoint: KEY4, name: 'Fernbedienung Panik', action: 'panic'},
    ]}});
    await page.goto('./');
    const haus = card(page, 'haus');
    // the panic key: an alarm with the key's name, while disarmed; the disarm key ends it
    await press(KEY4);
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    await expect(haus).toContainText('Fernbedienung Panik');
    await press(KEY3);
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    await api('POST', 'areas/haus/acknowledge');

    // a window is open: the key does not arm, and the log says why
    await report(WINDOW, 1);
    await expect(haus.getByTestId('readiness')).toContainText('Not ready');
    await press(KEY1);
    await page.goto('./#/log/haus');
    const list = page.getByTestId('log-list');
    const refused = list.locator('.hmm-tr', {hasText: 'Full protection refused - not ready: Fenster Küche'}).first();
    await expect(refused.getByTestId('log-who')).toHaveText('control device Fernbedienung Vollschutz');
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');
    // with the area's switch for control devices it arms anyway, the window bypassed and named
    await page.goto('./#/areas');
    await page.getByTestId('area-row-haus').getByTestId('area-edit').click();
    const area = page.getByTestId('area-dialog');
    const bypass = area.getByTestId('area-bypass');
    await expect(area.locator('label:has([data-testid="area-bypass"])')).toContainText('Control devices may arm anyway while sensors are open');
    await bypass.check();
    await area.getByTestId('area-save').click();
    await expect(area).toBeHidden();
    await press(KEY1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status, {timeout: 9000}).toBe('ARMED_FULL');
    await page.goto('./#/log/haus');
    await expect(list.locator('.hmm-tr', {hasText: 'Armed anyway - bypassed: Fenster Küche'}).first().getByTestId('log-who')).toHaveText('control device Fernbedienung Vollschutz');
    await press(KEY3);
    await report(WINDOW, 0);

    // a key that is a control device cannot become a panic sensor: the sensors' picker says so ...
    await page.goto('./#/sensors/garage');
    await page.getByTestId('sensor-add').click();
    const sensors = page.getByTestId('sensor-picker');
    await expect(sensors.getByTestId(`pick-${REMOTE}:1`)).toBeDisabled();
    await expect(sensors.getByTestId(`pick-${REMOTE}:1`)).toContainText('is a control device of the area Haus');
    // ... and typed by hand it is refused when it is saved, with the reason
    await sensors.getByTestId('sensor-manual').fill(`${REMOTE}:1/PRESS_LONG`);
    await sensors.getByTestId('sensor-manual-ok').click();
    const sensor = page.getByTestId('sensor-dialog');
    await sensor.getByTestId('sensor-save').click();
    await expect(sensor.getByTestId('sensor-error')).toContainText('a key is a control device or a sensor, not both');
    await sensor.getByTestId('sensor-cancel').click();
    // the other way round: a key that is a panic sensor cannot be picked as a control device
    const dp = 'HmIP-RF/000A0000000006:1/PRESS_LONG';
    expect((await api('PUT', 'areas/garage', {area: {...SEED.garage, sensors: [...(SEED.garage!.sensors as unknown[]), {datapoint: dp, name: 'Paniktaster', kind: 'panic', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: []}]}})).ok).toBe(true);
    await page.goto('./#/controls/haus');
    await page.getByTestId('control-add').click();
    const picker = page.getByTestId('control-picker');
    const taken = picker.getByTestId('pick-HmIP-RF/000A0000000006:1/PRESS_SHORT');
    await expect(taken).toBeDisabled();
    await expect(taken).toContainText('is a sensor of the area Garage');
    // by hand: refused when saved; and a long press is no control device's
    const dialog = page.getByTestId('control-dialog');
    await picker.getByTestId('control-manual').fill('HmIP-RF/000A0000000006:1/PRESS_SHORT');
    await picker.getByTestId('control-manual-ok').click();
    await dialog.getByTestId('control-save').click();
    await expect(dialog.getByTestId('control-error')).toContainText('a key is a control device or a sensor, not both');
    await dialog.getByTestId('control-cancel').click();
    await page.getByTestId('control-add').click();
    await picker.getByTestId('control-manual').fill(`${REMOTE}:2/PRESS_LONG`);
    await picker.getByTestId('control-manual-ok').click();
    await dialog.getByTestId('control-save').click();
    await expect(dialog.getByTestId('control-error')).toContainText('PRESS_LONG is not a press a control device takes');
    await dialog.getByTestId('control-cancel').click();
    expect(await controlsOf('haus')).toHaveLength(3);
});

test('a login that only operates sees the control devices and changes none', async ({page}) => {
    await api('PUT', 'areas/haus', {area: {...SEED.haus, controls: [{datapoint: KEY1, name: 'Fernbedienung Vollschutz', action: 'arm_full'}]}});
    await level(page, 'operate');
    await page.goto('./#/controls/haus');
    await expect(page.getByTestId(`control-${KEY1}`)).toContainText('Fernbedienung Vollschutz');
    await expect(page.getByTestId('control-add')).toHaveCount(0);
    await expect(page.getByTestId('control-edit')).toHaveCount(0);
    await expect(page.getByTestId('control-delete')).toHaveCount(0);
});

test('the control devices in German', async ({browser}, info) => {
    await api('PUT', 'areas/haus', {area: {...SEED.haus, controls: [{datapoint: KEY1, name: 'Fernbedienung Vollschutz', action: 'arm_full'}, {datapoint: KEY4, name: 'Fernbedienung Panik', action: 'panic'}]}});
    const context = await browser.newContext({...info.project.use, locale: 'de-DE'});
    const page = await context.newPage();
    await page.goto('./#/controls/haus');
    await expectPlace(page, 'controls', 'Bedienteile');
    await expect(page.getByTestId('controls')).toContainText('Bedienteile');
    await expect(page.getByTestId('control-add')).toHaveText('Bedienteil hinzufügen');
    await expect(page.getByTestId(`control-${KEY1}`).getByTestId('control-action')).toHaveText('Vollschutz');
    await expect(page.getByTestId(`control-${KEY4}`).getByTestId('control-action')).toHaveText('Panik');
    await expect(page.getByTestId(`control-${KEY1}`).getByTestId('control-state')).toHaveText('bereit');
    await page.goto('./#/areas');
    await page.getByTestId('area-row-haus').getByTestId('area-edit').click();
    await expect(page.getByTestId('area-dialog')).toContainText('Scharf/Unscharf über lite-rpc erlauben');
    await expect(page.getByTestId('area-dialog')).toContainText('Bedienteile dürfen trotzdem scharf schalten');
    await context.close();
});
