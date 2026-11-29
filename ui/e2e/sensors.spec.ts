import {expect, test} from '@playwright/test';

import {overview, report, restore} from './house.js';

// The sensors of an area: added through the picker with what the channel proposes, held to the
// device when they are saved, watched live - the walk test - changed and removed.

test.beforeEach(restore);
test.afterAll(restore);

const TERRACE = 'HmIP-RF/000A0000000007:1';

test('a sensor is picked, set up, watched live, changed and removed', async ({page}) => {
    await page.goto('./#/sensors/garage');
    await expect(page.getByTestId('sensor-table')).toContainText('Garagentor');
    await page.getByTestId('sensor-add').click();
    const picker = page.getByTestId('sensor-picker');
    await expect(picker).toBeVisible();
    // the channels that look like sensors, with the system's names; no siren, no plug
    await expect(picker.getByTestId(`pick-${TERRACE}`)).toContainText('Terrassentür');
    await expect(picker.getByTestId('pick-HmIP-RF/000B0000000001:3')).toHaveCount(0);
    // the one that is this area's already cannot be picked again
    await expect(picker.getByTestId('pick-HmIP-RF/000A0000000008:1')).toBeDisabled();
    await expect(picker.getByTestId('pick-HmIP-RF/000A0000000008:1')).toContainText('is a sensor of this area');
    // (a sensor may be watched by two areas: the front door is the house's and can be the garage's)
    await expect(picker.getByTestId('pick-HmIP-RF/000A0000000001:1')).toBeEnabled();
    await picker.getByTestId('picker-search').fill('nothing like this');
    await expect(picker.getByTestId('picker-none')).toBeVisible();
    await picker.getByTestId('picker-search').fill('terrasse');
    await expect(picker.locator('.alm-picker-item')).toHaveCount(1);
    await picker.getByTestId(`pick-${TERRACE}`).click();

    // what the channel proposes: a window at both levels, "OPEN" as the active value, its name
    const dialog = page.getByTestId('sensor-dialog');
    await expect(dialog.getByTestId('sensor-ref')).toHaveText(`${TERRACE}/STATE`);
    await expect(dialog.getByTestId('sensor-name')).toHaveValue('Terrassentür');
    await expect(dialog.getByTestId('sensor-kind')).toHaveValue('window');
    await expect(dialog.getByTestId('sensor-perimeter')).toBeChecked();
    await expect(dialog.getByTestId('sensor-full')).toBeChecked();
    await expect(dialog.getByTestId('sensor-active')).toHaveValue('OPEN');
    await expect(dialog.getByTestId('sensor-silent')).toBeDisabled();
    // a hazard sensor is always active and has no levels: the form follows the kind
    await dialog.getByTestId('sensor-kind').selectOption('hazard');
    await expect(dialog.getByTestId('sensor-perimeter')).toBeDisabled();
    await expect(dialog.getByTestId('sensor-perimeter')).not.toBeChecked();
    await expect(dialog.getByTestId('sensor-entry')).toBeDisabled();
    await dialog.getByTestId('sensor-kind').selectOption('door');
    await expect(dialog.getByTestId('sensor-perimeter')).toBeChecked();
    await dialog.getByTestId('sensor-entry').check();
    await dialog.getByTestId('sensor-open').check();

    // a value the device does not have is refused, and said at the sensor
    await dialog.getByTestId('sensor-active').fill('AUF');
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog.getByTestId('sensor-error')).toContainText('AUF');
    await dialog.getByTestId('sensor-active').fill('OPEN');
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog).toBeHidden();

    const row = page.getByTestId(`sensor-${TERRACE}/STATE`);
    await expect(row).toContainText('Terrassentür');
    await expect(row).toContainText('entry delay');
    await expect(row).toContainText('may be open');
    await expect(row.getByTestId('sensor-state')).toHaveText('closed');
    await expect(row.getByTestId('sensor-last')).toHaveText('–');
    expect((await overview()).areas.find((a) => a.key === 'garage')!.config.sensors).toHaveLength(2);

    // the walk test: the door opens - the state follows, and when it last became active
    const pill = (await row.getByTestId('sensor-state').boundingBox())!;
    await report(`${TERRACE}/STATE`, 1);
    await expect(row.getByTestId('sensor-state')).toHaveText('open');
    await expect(row.getByTestId('sensor-last')).toHaveText(/^\d+ s ago$/);
    // (the pill keeps its box whatever it says)
    expect((await row.getByTestId('sensor-state').boundingBox())!.width).toBe(pill.width);
    await report(`${TERRACE}/STATE`, 0);
    await expect(row.getByTestId('sensor-state')).toHaveText('closed');
    await expect(row.getByTestId('sensor-last')).toHaveText(/^\d+ s ago$/);

    // changed
    await row.getByTestId('sensor-edit').click();
    await expect(dialog.getByTestId('sensor-name')).toHaveValue('Terrassentür');
    await expect(dialog.getByTestId('sensor-entry')).toBeChecked();
    await dialog.getByTestId('sensor-name').fill('Terrasse');
    await dialog.getByTestId('sensor-entry').uncheck();
    await dialog.getByTestId('sensor-full').uncheck();
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog).toBeHidden();
    await expect(row).toContainText('Terrasse');
    await expect(row).not.toContainText('entry delay');

    // removed, after a question
    await row.getByTestId('sensor-delete').click();
    await expect(page.getByTestId('sensor-remove')).toContainText('Terrasse is no longer watched');
    await page.getByTestId('sensor-remove-yes').click();
    await expect(row).toHaveCount(0);
    expect((await overview()).areas.find((a) => a.key === 'garage')!.config.sensors).toHaveLength(1);
});

test('a key is a panic sensor; a datapoint by hand is held to the system', async ({page}) => {
    await page.goto('./#/sensors/garage');
    await page.getByTestId('sensor-add').click();
    const picker = page.getByTestId('sensor-picker');
    await picker.getByTestId('picker-search').fill('Schlüsselbund Taste 1');
    await picker.getByTestId('pick-HmIP-RF/000A0000000006:1').click();
    const dialog = page.getByTestId('sensor-dialog');
    // two datapoints to choose from, the long press first
    await expect(dialog.getByTestId('sensor-datapoint')).toHaveValue('PRESS_LONG');
    await expect(dialog.getByTestId('sensor-kind')).toHaveValue('panic');
    await expect(dialog.getByTestId('sensor-silent')).toBeEnabled();
    await dialog.getByTestId('sensor-datapoint').selectOption('PRESS_SHORT');
    await expect(dialog.getByTestId('sensor-ref')).toHaveText('HmIP-RF/000A0000000006:1/PRESS_SHORT');
    await dialog.getByTestId('sensor-silent').check();
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog).toBeHidden();
    const row = page.getByTestId('sensor-HmIP-RF/000A0000000006:1/PRESS_SHORT');
    await expect(row).toContainText('silent');
    await expect(row).toContainText('Panic');

    // by hand: a channel the system does not have
    await page.getByTestId('sensor-add').click();
    await picker.getByTestId('sensor-manual').fill('HmIP-RF/NOSUCH:1/STATE');
    await picker.getByTestId('sensor-manual-ok').click();
    await expect(dialog.getByTestId('sensor-ref')).toHaveText('HmIP-RF/NOSUCH:1/STATE');
    await expect(dialog.getByTestId('sensor-kind')).toHaveValue('window');
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog.getByTestId('sensor-error')).toHaveText('the system has no such channel');
    // a key's press typed by hand is proposed as a panic key
    await dialog.getByTestId('sensor-cancel').click();
    await page.getByTestId('sensor-add').click();
    await picker.getByTestId('sensor-manual').fill('BidCos-RF/BidCoS-RF:1/PRESS_SHORT');
    await picker.getByTestId('sensor-manual-ok').click();
    await expect(dialog.getByTestId('sensor-kind')).toHaveValue('panic');
    await expect(dialog.getByTestId('sensor-perimeter')).toBeDisabled();
    // and what is no datapoint at all
    await dialog.getByTestId('sensor-cancel').click();
    await page.getByTestId('sensor-add').click();
    await picker.getByTestId('sensor-manual').fill('nonsense');
    await picker.getByTestId('sensor-manual-ok').click();
    await dialog.getByTestId('sensor-save').click();
    await expect(dialog.getByTestId('sensor-error')).toContainText('is not a datapoint');
});
