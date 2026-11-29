import {expect, test} from '@playwright/test';

import {api, overview, quiet, report, SMOKE, WINDOW} from './house.js';

// The alarm log: what happened, the newest first, by area and by what it is about, and as CSV.

test.beforeEach(quiet);
test.afterAll(quiet);

test('the log names who did what, by area and by kind, and exports as CSV', async ({page}) => {
    await report(WINDOW, 1);
    // (the report is on its way through the system's stream: armed once the addon has it)
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.sensors.some((s) => s.active)).toBe(true);
    // a refusal is in the log in the page's words, with the sensor that was in the way
    expect((await api('POST', 'areas/haus/arm', {level: 'perimeter'})).status).toBe(409);
    expect((await api('POST', 'areas/haus/arm', {level: 'perimeter', anyway: true, expect: [WINDOW]})).ok).toBe(true);
    await api('POST', 'areas/garage/arm', {level: 'full'});
    await report(SMOKE, 1);
    await expect.poll(async () => (await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('TRIGGERED');
    await api('POST', 'areas/haus/silence');
    await api('POST', 'areas/haus/disarm');
    await api('POST', 'areas/haus/acknowledge');
    await report('HmIP-RF/000A0000000002:0/LOW_BAT', true);

    await page.goto('./#/log');
    const list = page.getByTestId('log-list');
    await expect(list).toContainText('Battery low: Fenster Küche');
    await expect(list).toContainText('Alarm (Hazard): Rauchmelder Flur');
    await expect(list).toContainText('Armed anyway - bypassed: Fenster Küche');
    await expect(list).toContainText('Armed: Full protection');
    await expect(list).toContainText('Perimeter refused - not ready: Fenster Küche');
    // who: the login's name, and the area while all are shown
    const armed = list.locator('.hmm-tr', {hasText: 'Armed: Perimeter'}).first();
    await expect(armed).toContainText('Haus');
    await expect(armed.getByTestId('log-who')).toHaveText('dev');
    // the newest first
    const texts = await list.locator('.alm-log-text').allTextContents();
    expect(texts.indexOf('Battery low: Fenster Küche')).toBeLessThan(texts.indexOf('Alarm acknowledged'));
    expect(texts.indexOf('Alarm acknowledged')).toBeLessThan(texts.indexOf('Siren silenced'));

    // by what it is about
    await page.getByTestId('log-category').selectOption('alarm');
    await expect(list).toContainText('Siren silenced');
    await expect(list).not.toContainText('Battery low');
    await expect(list).not.toContainText('Armed: Perimeter');
    await page.getByTestId('log-category').selectOption('trouble');
    await expect(list).toContainText('Battery low: Fenster Küche');
    await expect(list).not.toContainText('Siren silenced');
    await page.getByTestId('log-category').selectOption('arming');
    await expect(list).toContainText('Disarmed');
    await page.getByTestId('log-category').selectOption('');

    // by area
    await page.getByTestId('area-pick-garage').click();
    await expect(list).toContainText('Armed: Full protection');
    await expect(list).not.toContainText('Rauchmelder Flur');
    expect(await page.evaluate(() => location.hash)).toBe('#/log/garage');
    // (one area's log: the area's column is gone)
    await expect(list.getByRole('columnheader', {name: 'Area'})).toHaveCount(0);
    // (the table draws the rows that are in view; the count is the log's)
    const n = ((await (await api('GET', 'log?area=garage')).json()) as {entries: unknown[]}).entries.length;
    await expect(page.getByTestId('log-count')).toHaveText(`${n} entries`);

    // it follows what happens while it is shown
    await api('POST', 'areas/garage/disarm');
    await expect(list.locator('.hmm-tr').first()).toContainText('Disarmed');

    // the table's own: a search over every column, and sorting by a click on a label
    await list.getByPlaceholder('Search…').fill('full protection');
    await expect(list.locator('.hmm-tr').first()).toContainText('Armed: Full protection');
    for (const text of await list.locator('.hmm-tr').allInnerTexts()) expect(text).toContain('Full protection');
    await list.getByPlaceholder('Search…').fill('');
    await list.getByRole('columnheader', {name: 'Time'}).click();
    await expect(list.locator('.hmm-tr').first()).not.toContainText('Disarmed');

    // as a file: the texts as the page shows them
    const href = await page.getByTestId('log-csv').getAttribute('href');
    const csv = decodeURIComponent(href!.replace(/^data:text\/csv;charset=utf-8,/, ''));
    expect(csv).toContain('Time,Area,Event,By,State');
    expect(csv).toContain('Garage,Armed: Full protection,dev,Full protection');
    await expect(page.getByTestId('log-csv')).toHaveAttribute('download', 'alarm-log.csv');
});
