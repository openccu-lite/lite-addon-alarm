import {expect, test} from '@playwright/test';

import {expectPlace, place, quiet} from './house.js';

// The page in the address: every tab, and for the sensors, the outputs and the log the area,
// is a hash route - a reload stays, a link opens the place, back and forward walk through what
// was shown, and an address the page does not know is put right in place.

test.beforeAll(quiet);

const hash = (page: import('@playwright/test').Page) => page.evaluate(() => location.hash);

test('every tab has its address: a click, a reload, back and forward', async ({page}) => {
    await page.goto('./');
    await expect(page.getByTestId('page-dashboard')).toBeVisible();
    // opened without a hash the address stays clean until the first step
    expect(await hash(page)).toBe('');
    const steps: [string, string, string][] = [
        ['Areas', 'areas', '#/areas'],
        ['Sensors', 'sensors', '#/sensors/garage'],
        ['Outputs', 'outputs', '#/outputs/garage'],
        ['Control devices', 'controls', '#/controls/garage'],
        ['Alarm log', 'log', '#/log'],
    ];
    for (const [name, id, want] of steps) {
        await expectPlace(page, id, name);
        await place(page, id).click();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        await expect.poll(() => hash(page)).toBe(want);
        await page.reload();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        expect(await hash(page)).toBe(want);
    }
    // back walks through them down to the clean address, forward up again
    for (const [, id, want] of [...steps].reverse().slice(1)) {
        await page.goBack();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        expect(await hash(page)).toBe(want);
    }
    await page.goBack();
    await expect(page.getByTestId('page-dashboard')).toBeVisible();
    expect(await hash(page)).toBe('');
    await page.goForward();
    await expect(page.getByTestId('page-areas')).toBeVisible();
    await page.goForward();
    await expect(page.getByTestId('page-sensors')).toBeVisible();
    expect(await hash(page)).toBe('#/sensors/garage');
});

test('a link opens the place: an area\'s sensors, its outputs, its log', async ({page}) => {
    await page.goto('./#/sensors/haus');
    await expect(page.getByTestId('sensor-table')).toContainText('Haustür');
    await expect(page.getByTestId('area-pick-haus')).toHaveAttribute('aria-selected', 'true');
    // the other area by its button: a step of its own, which back undoes
    await page.getByTestId('area-pick-garage').click();
    await expect(page.getByTestId('sensor-table')).toContainText('Garagentor');
    expect(await hash(page)).toBe('#/sensors/garage');
    await page.goBack();
    await expect(page.getByTestId('sensor-table')).toContainText('Haustür');

    await page.goto('./#/outputs/haus');
    await expect(page.getByTestId('output-table')).toContainText('Sirene Flur');
    // the tab keeps the area when the next tab shows one too
    await place(page, 'sensors').click();
    await expect.poll(() => hash(page)).toBe('#/sensors/haus');

    await page.goto('./#/log/garage');
    await expect(page.getByTestId('page-log')).toBeVisible();
    await expect(page.getByTestId('area-pick-garage')).toHaveAttribute('aria-selected', 'true');
    await page.getByTestId('area-all').click();
    await expect.poll(() => hash(page)).toBe('#/log');

    // the dashboard's own links are addresses too
    await page.goto('./');
    await page.getByTestId('to-log').click();
    await expect(page.getByTestId('page-log')).toBeVisible();
    await page.goBack();
    await page.getByTestId('area-haus').locator('.alm-card-count').click();
    await expect(page.getByTestId('sensor-table')).toContainText('Haustür');
    expect(await hash(page)).toBe('#/sensors/haus');
});

test('an address the page does not know is put right in place', async ({page}) => {
    for (const [from, id, want] of [
        ['#/nonsense', 'dashboard', '#/dashboard'],
        ['#/sensors/nowhere', 'sensors', '#/sensors/garage'],
        ['#/sensors', 'sensors', '#/sensors/garage'],
        ['#outputs', 'outputs', '#/outputs/garage'],
        ['#/log/nowhere', 'log', '#/log'],
        ['#/areas/haus', 'areas', '#/areas'],
        ['#/sensors/%E0%A4%A', 'sensors', '#/sensors/garage'],
    ] as const) {
        await page.goto('about:blank');
        await page.goto('./' + from);
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        await expect.poll(() => hash(page), `the address for ${from}`).toBe(want);
        // in place: back leaves the page, it does not land on the wrong address again
        await page.goBack();
        expect(page.url()).toBe('about:blank');
    }
});

test('the page in a frame, as the system\'s shell shows it, keeps its routes', async ({page}) => {
    await page.setContent(`<iframe id="f" src="${test.info().project.use.baseURL}?theme=dark&lang=de#/log" style="width:100%;height:600px;border:0"></iframe>`);
    const frame = page.frameLocator('#f');
    await expect(frame.getByTestId('page-log')).toBeVisible();
    await place(frame, 'dashboard').click();
    await expect(frame.getByTestId('page-dashboard')).toBeVisible();
    expect(await page.frames()[1]!.evaluate(() => location.hash)).toBe('#/dashboard');
});
