import {expect, test} from '@playwright/test';

import {api, card, overview, restore} from './house.js';

// The areas: created, changed and removed on their page, at most eight, with the times and
// the switches of an area's file.

test.beforeEach(restore);
test.afterAll(restore);

test('an area is created with its times and switches, changed, and removed', async ({page}) => {
    await page.goto('./#/areas');
    await expect(page.getByTestId('area-count')).toHaveText('2 of 8');
    await page.getByTestId('area-new').click();
    const dialog = page.getByTestId('area-dialog');
    await expect(dialog).toBeVisible();
    // the defaults
    await expect(dialog.getByTestId('area-exit-perimeter')).toHaveValue('0');
    await expect(dialog.getByTestId('area-exit-full')).toHaveValue('30');
    await expect(dialog.getByTestId('area-entry')).toHaveValue('30');
    await expect(dialog.getByTestId('area-alarm')).toHaveValue('180');
    await expect(dialog.getByTestId('area-light')).toHaveValue('60');
    await expect(dialog.getByTestId('area-alarms')).toHaveValue('3');

    // what cannot be is said at its field, and nothing is saved
    await dialog.getByTestId('area-save').click();
    await expect(dialog.getByTestId('area-name-error')).toHaveText('A name is needed.');
    await dialog.getByTestId('area-name').fill('haus');
    await expect(dialog.getByTestId('area-name-error')).toHaveText('An area with this name exists.');
    await dialog.getByTestId('area-name').fill('Büro');
    await dialog.getByTestId('area-alarm').fill('5');
    await expect(dialog.getByTestId('area-alarm-error')).toHaveText('A whole number from 20 to 600.');
    await dialog.getByTestId('area-alarm').fill('120');
    await dialog.getByTestId('area-light').fill('1');
    await expect(dialog.getByTestId('area-light-error')).toHaveText('Not shorter than the alarm duration.');
    await dialog.getByTestId('area-light').fill('10');
    await dialog.getByTestId('area-exit-full').fill('45');
    await dialog.getByTestId('area-entry').fill('20');
    await dialog.getByTestId('area-alarms').fill('5');
    for (const id of ['area-silent', 'area-unreachable', 'area-rpc', 'area-bypass']) await dialog.getByTestId(id).check();
    await dialog.getByTestId('area-save').click();
    await expect(dialog).toBeHidden();

    const row = page.getByTestId('area-row-buero');
    await expect(row).toContainText('Büro');
    await expect(row.getByTestId('area-status')).toHaveText('Disarmed');
    await expect(page.getByTestId('area-count')).toHaveText('3 of 8');
    const saved = (await overview()).areas.find((a) => a.key === 'buero')!.config;
    expect(saved).toMatchObject({name: 'Büro', exit_delay: {perimeter: 0, full: 45}, entry_delay: 20, alarm_duration: 120, light_duration: 600, alarms_per_arming: 5, silent: true, unreachable_is_alarm: true, rpc_may_disarm: true, programs_may_bypass: true});

    // it is on the dashboard, and can be armed
    await page.goto('./');
    await expect(card(page, 'buero').getByTestId('status')).toHaveText('Disarmed');
    await card(page, 'buero').getByTestId('arm-perimeter').click();
    await expect(card(page, 'buero').getByTestId('status')).toHaveText('Perimeter');

    // changed: the form holds what is kept
    await page.goto('./#/areas');
    // (armed: it cannot be removed)
    await expect(row.getByTestId('area-delete')).toBeDisabled();
    await row.getByTestId('area-edit').click();
    await expect(dialog.getByTestId('area-name')).toHaveValue('Büro');
    await expect(dialog.getByTestId('area-light')).toHaveValue('10');
    await expect(dialog.getByTestId('area-rpc')).toBeChecked();
    await dialog.getByTestId('area-name').fill('Büro oben');
    await dialog.getByTestId('area-rpc').uncheck();
    await dialog.getByTestId('area-save').click();
    await expect(dialog).toBeHidden();
    await expect(row).toContainText('Büro oben');
    // (the state is kept across the change, and so is the key)
    await expect(row.getByTestId('area-status')).toHaveText('Perimeter');
    expect((await overview()).areas.find((a) => a.key === 'buero')!.config).toMatchObject({name: 'Büro oben', rpc_may_disarm: false});

    // removed, after a question in the page's own dialog
    await api('POST', 'areas/buero/disarm');
    await expect(row.getByTestId('area-delete')).toBeEnabled();
    await row.getByTestId('area-delete').click();
    const question = page.getByTestId('area-remove');
    await expect(question).toContainText('Büro oben');
    await question.getByTestId('area-remove-no').click();
    await expect(row).toBeVisible();
    await row.getByTestId('area-delete').click();
    await question.getByTestId('area-remove-yes').click();
    await expect(row).toHaveCount(0);
    await expect(page.getByTestId('area-count')).toHaveText('2 of 8');
});

test('a system has at most eight areas', async ({page}) => {
    for (let i = 3; i <= 8; i++) {
        const res = await api('POST', 'areas', {area: {name: `Bereich ${i}`, exit_delay: {perimeter: 0, full: 30}, entry_delay: 30, alarm_duration: 180, light_duration: 3600, alarms_per_arming: 3, sensors: [], outputs: []}});
        expect(res.ok).toBe(true);
    }
    await page.goto('./#/areas');
    await expect(page.getByTestId('area-count')).toHaveText('8 of 8');
    await expect(page.getByTestId('area-new')).toBeDisabled();
    await expect(page.getByTestId('area-new')).toHaveAttribute('title', 'A system has at most 8 areas.');
    // and the addon holds it too
    const res = await api('POST', 'areas', {area: {name: 'Bereich 9', exit_delay: {perimeter: 0, full: 30}, entry_delay: 30, alarm_duration: 180, light_duration: 3600, alarms_per_arming: 3, sensors: [], outputs: []}});
    expect(res.status).toBe(409);
    // eight panels on the dashboard, none wider than the window
    await page.goto('./');
    await expect(page.locator('.alm-card')).toHaveCount(8);
    const fit = await page.evaluate(() => ({page: document.documentElement.scrollWidth, window: document.documentElement.clientWidth}));
    expect(fit.page).toBe(fit.window);
});

// Messages are the addon Notify's: the page says whether it is installed, and then which rules
// make messages of an area's datapoints. (The second daemon of the configuration runs as if
// Notify were installed.)
test('the page says how an alarm becomes a message, with and without the addon that sends them', async ({page}) => {
    await page.goto('./#/areas');
    await expect(page.getByTestId('notify-missing')).toContainText('sends no messages itself');
    await expect(page.getByTestId('notify-rules')).toHaveCount(0);
    await expect(page.getByTestId('help-notifications')).toHaveAttribute('href', 'docs/en/#notifications');

    const base = 'http://127.0.0.1:18312/addons/alarm/';
    await fetch(`${base}api/v1/areas`, {method: 'POST', headers: {'X-CCU-Addon-Request': '1', 'Content-Type': 'application/json'}, body: JSON.stringify({area: {name: 'Werkstatt', exit_delay: {perimeter: 0, full: 30}, entry_delay: 30, alarm_duration: 180, light_duration: 3600, alarms_per_arming: 3, sensors: [], outputs: []}})});
    await page.goto(`${base}#/areas`);
    await expect(page.getByTestId('notify-installed')).toContainText('Notify is installed');
    await expect(page.getByTestId('notify-open')).toHaveAttribute('href', '/nav/notify');
    await expect(page.getByTestId('notify-device-werkstatt')).toHaveText('area-werkstatt:1');
    await expect(page.getByTestId('notify-rule-alarm')).toContainText('ALARM_SENSOR');
    await expect(page.getByTestId('notify-rule-full')).toContainText('is equal to 3');
    await expect(page.getByTestId('notify-rules').locator('tbody tr')).toHaveCount(7);
    // nothing reaches out of the window, at a phone's width either
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(page.viewportSize()!.width);
    await fetch(`${base}api/v1/areas/werkstatt`, {method: 'DELETE', headers: {'X-CCU-Addon-Request': '1'}});
});
