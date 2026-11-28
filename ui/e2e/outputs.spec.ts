import {expect, test} from '@playwright/test';

import {api, doing, overview, restore, writes} from './house.js';

// The outputs of an area: a siren picked with its tone and light, and "Test" - five seconds,
// only while the area is disarmed, noted in the log, and never without a time limit.

test.beforeEach(restore);
test.afterAll(restore);

const GARAGE_SIREN = 'HmIP-RF/000B0000000004:3';

test('a siren is picked with its tone, tested for five seconds, and removed', async ({page}) => {
    await page.goto('./#/outputs/garage');
    await expect(page.getByTestId('outputs-none')).toBeVisible();
    await page.getByTestId('output-add').click();
    const picker = page.getByTestId('output-picker');
    // the channels that can be an output; a sensor is none
    await expect(picker.getByTestId(`pick-${GARAGE_SIREN}`)).toContainText('Sirene Garage');
    await expect(picker.getByTestId('pick-HmIP-RF/000A0000000001:1')).toHaveCount(0);
    // an output is one area's: the house's siren cannot be the garage's too
    await expect(picker.getByTestId('pick-HmIP-RF/000B0000000001:3')).toBeDisabled();
    await expect(picker.getByTestId('pick-HmIP-RF/000B0000000001:3')).toContainText('is an output of Haus');
    // a switch that takes no on-time cannot be switched on for a time: shown, not offered
    await expect(picker.getByTestId('pick-BidCos-Wired/PEQ0000001:3')).toBeDisabled();
    await expect(picker.getByTestId('pick-BidCos-Wired/PEQ0000001:3')).toContainText('cannot be switched on for a time');
    await picker.getByTestId(`pick-${GARAGE_SIREN}`).click();

    const dialog = page.getByTestId('output-dialog');
    await expect(dialog.getByTestId('output-ref')).toHaveText(GARAGE_SIREN);
    await expect(dialog.getByTestId('output-name')).toHaveValue('Sirene Garage');
    await expect(dialog.getByTestId('output-type')).toHaveValue('siren');
    for (const k of ['intrusion', 'tamper', 'panic', 'hazard']) await expect(dialog.getByTestId(`output-on-${k}`)).toBeChecked();
    // the siren's own lists, without the entries that switch it off
    const tones = await dialog.getByTestId('output-tone').locator('option').allTextContents();
    expect(tones).toContain('Frequency falling');
    expect(tones.join()).not.toContain('Disable');
    expect((await dialog.getByTestId('output-light').locator('option').allTextContents()).length).toBeGreaterThan(3);
    await dialog.getByTestId('output-tone').selectOption('FREQUENCY_FALLING');
    await dialog.getByTestId('output-light').selectOption('FLASHING_BOTH_REPEATING');
    await dialog.getByTestId('output-confirm').check();
    // an output that reacts to nothing is none
    for (const k of ['intrusion', 'tamper', 'panic', 'hazard']) await dialog.getByTestId(`output-on-${k}`).uncheck();
    await expect(dialog.getByTestId('output-save')).toBeDisabled();
    await dialog.getByTestId('output-on-intrusion').check();
    await dialog.getByTestId('output-on-hazard').check();
    await dialog.getByTestId('output-save').click();
    await expect(dialog).toBeHidden();

    const row = page.getByTestId(`output-${GARAGE_SIREN}`);
    await expect(row).toContainText('Sirene Garage');
    await expect(row).toContainText('confirmation tones');
    await expect(row.getByTestId('output-state')).toHaveText('off');
    expect((await overview()).areas.find((a) => a.key === 'garage')!.config.outputs).toMatchObject([{channel: GARAGE_SIREN, type: 'siren', on: ['intrusion', 'hazard'], confirm: true, values: {ACOUSTIC_ALARM_SELECTION: 'FREQUENCY_FALLING', OPTICAL_ALARM_SELECTION: 'FLASHING_BOTH_REPEATING'}}]);

    // Test: the siren sounds with the tone that was chosen, for five seconds and not a second more
    const button = (await row.getByTestId('output-test').boundingBox())!;
    const before = (await writes()).length;
    await row.getByTestId('output-test').click();
    await expect(row.getByTestId('output-state')).toHaveText('test running');
    await expect(row.getByTestId('output-test')).toBeDisabled();
    expect((await row.getByTestId('output-test').boundingBox())!.width).toBe(button.width);
    await expect.poll(async () => (await doing(GARAGE_SIREN)).doing.Acoustic).toBe('FREQUENCY_FALLING');
    // (one write: tone, light and the duration in seconds - the stop's is one second)
    const sent = (await writes()).slice(before).filter((w) => w.Address === '000B0000000004:3' && Number(w.Values.DURATION_VALUE) > 1);
    expect(sent).toHaveLength(1);
    expect(Number(sent[0]!.Values.DURATION_VALUE)).toBeLessThanOrEqual(5);
    expect(Number(sent[0]!.Values.DURATION_VALUE)).toBeGreaterThanOrEqual(4);
    expect((await doing(GARAGE_SIREN)).doing.Forever).toBe(false);
    // off again by itself
    await expect.poll(async () => (await doing(GARAGE_SIREN)).doing.Acoustic, {timeout: 9000}).toBe('');
    await expect(row.getByTestId('output-state')).toHaveText('off', {timeout: 9000});
    await expect(row.getByTestId('output-test')).toBeEnabled();
    expect((await doing(GARAGE_SIREN)).unlimited ?? []).toEqual([]);
    // noted in the alarm log
    await page.goto('./#/log/garage');
    await expect(page.getByTestId('log-list')).toContainText('Output tested: Sirene Garage');

    // only while disarmed: the armed area's button is off and says why, and the addon refuses too
    await api('POST', 'areas/garage/arm', {level: 'perimeter'});
    await page.goto('./#/outputs/garage');
    await expect(row.getByTestId('output-test')).toBeDisabled();
    await expect(page.getByTestId('test-note')).toContainText('only while the area is disarmed');
    const refused = await api('POST', 'areas/garage/test', {channel: GARAGE_SIREN});
    expect(refused.status).toBe(409);
    await api('POST', 'areas/garage/disarm');
    await expect(row.getByTestId('output-test')).toBeEnabled();

    // changed, then removed
    await row.getByTestId('output-edit').click();
    await expect(dialog.getByTestId('output-tone')).toHaveValue('FREQUENCY_FALLING');
    await dialog.getByTestId('output-name').fill('Hupe');
    await dialog.getByTestId('output-not-silent').check();
    await dialog.getByTestId('output-save').click();
    await expect(dialog).toBeHidden();
    await expect(row).toContainText('Hupe');
    await expect(row).toContainText('not at a silent alarm');
    await row.getByTestId('output-delete').click();
    await page.getByTestId('output-remove-yes').click();
    await expect(row).toHaveCount(0);
});

test('a dimmer is a light with its brightness; a light is tested like a siren', async ({page}) => {
    await page.goto('./#/outputs/garage');
    await page.getByTestId('output-add').click();
    await page.getByTestId('output-picker').getByTestId('pick-HmIP-RF/000B0000000003:4').click();
    const dialog = page.getByTestId('output-dialog');
    await expect(dialog.getByTestId('output-type')).toHaveValue('light');
    await expect(dialog.getByTestId('output-tone')).toHaveCount(0);
    await dialog.getByTestId('output-level').fill('40');
    await dialog.getByTestId('output-save').click();
    await expect(dialog).toBeHidden();
    expect((await overview()).areas.find((a) => a.key === 'garage')!.config.outputs).toMatchObject([{type: 'light', values: {LEVEL: 0.4}}]);
    const row = page.getByTestId('output-HmIP-RF/000B0000000003:4');
    await row.getByTestId('output-test').click();
    await expect(row.getByTestId('output-state')).toHaveText('test running');
    await expect.poll(async () => (await doing('HmIP-RF/000B0000000003:4')).doing.On).toBe(true);
    const sent = (await writes()).filter((w) => w.Address === '000B0000000003:4' && w.Values.LEVEL === 0.4);
    expect(sent.length).toBeGreaterThan(0);
    expect(Number(sent[sent.length - 1]!.Values.ON_TIME)).toBeLessThanOrEqual(5);
    expect(Number(sent[sent.length - 1]!.Values.ON_TIME)).toBeGreaterThanOrEqual(4);
    // as a switch it has no "not at a silent alarm"
    await row.getByTestId('output-edit').click();
    await expect(dialog.getByTestId('output-level')).toHaveValue('40');
    await dialog.getByTestId('output-type').selectOption('switch');
    await expect(dialog.getByTestId('output-not-silent')).toHaveCount(0);
    await dialog.getByTestId('output-cancel').click();
});
