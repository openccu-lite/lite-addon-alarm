import {expect, test} from '@playwright/test';

// A system without an area (the second daemon of playwright.config.ts): the dashboard says what
// an area is and leads to the first one.

const BASE = 'http://127.0.0.1:18312/addons/alarm/';

test('without an area the dashboard leads to the first one', async ({page}) => {
    const clean = async () => {
        const o = (await (await fetch(`${BASE}api/v1/overview`)).json()) as {areas: {key: string}[]};
        for (const a of o.areas) await fetch(`${BASE}api/v1/areas/${a.key}`, {method: 'DELETE', headers: {'X-CCU-Addon-Request': '1'}});
    };
    await clean();
    await page.goto(BASE);
    await expect(page.getByTestId('no-areas')).toContainText('No area is set up yet');
    // the first steps are in the guide
    await expect(page.getByTestId('no-areas').getByTestId('help-howto')).toHaveAttribute('href', 'docs/en/#howto');
    await page.goto(BASE + '#/sensors');
    await expect(page.getByTestId('sensors-no-area')).toBeVisible();
    await page.goto(BASE + '#/outputs');
    await expect(page.getByTestId('outputs-no-area')).toBeVisible();
    await page.goto(BASE + '#/log');
    await expect(page.getByTestId('log-list')).toContainText('Nothing has happened yet.');
    await page.goto(BASE);
    await page.getByTestId('setup').click();
    await expect(page.getByTestId('areas-none')).toBeVisible();
    await page.getByTestId('area-new').click();
    await page.getByTestId('area-name').fill('Haus und Hof');
    await page.getByTestId('area-save').click();
    await expect(page.getByTestId('area-row-haus-und-hof')).toBeVisible();
    await page.locator('[data-nav=dashboard], #tab-dashboard').click();
    const card = page.getByTestId('area-haus-und-hof');
    await expect(card.getByTestId('status')).toHaveText('Disarmed');
    await expect(card.getByTestId('readiness')).toHaveText('Ready');
    // an area without a sensor arms at once; its exit delay is the default's thirty seconds
    await card.getByTestId('arm-perimeter').click();
    await expect(card.getByTestId('status')).toHaveText('Perimeter');
    await card.getByTestId('disarm').click();
    await expect(card.getByTestId('status')).toHaveText('Disarmed');
    await clean();
});
