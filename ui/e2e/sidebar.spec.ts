import {expect, test, type Page} from '@playwright/test';

import {alarmCount, api, expectAlarms, isPhone, place, quiet, report, SMOKE} from './house.js';

// The page's navigation is the panel at the side (the kit's Sidebar; src/nav.ts chooses): inside
// the system's shell, whose own bar is on top, the page adds no second bar. The panel is 208 px
// wide and folds to a rail of 44 px; below 768 px the rail is all that takes room and the panel
// opens over the page. The bar on top stays one line of code away (e2e/header.spec.ts).

const PANEL = 208;
const RAIL = 44;

test.beforeEach(quiet);
test.afterAll(quiet);

const box = async (page: Page, selector: string) =>
    page.evaluate((sel) => {
        const r = document.querySelector(sel)!.getBoundingClientRect();
        return {x: r.x, y: r.y, w: r.width, h: r.height};
    }, selector);

test('the panel at the side is the navigation, and there is no bar across the page', async ({page}, info) => {
    await page.goto('./');
    await expect(page.getByTestId('page-dashboard')).toBeVisible();
    const phone = isPhone(info.project.name);
    const size = page.viewportSize()!;
    // no bar: nothing of the page's own spans its width above the page
    await expect(page.getByTestId('header')).toHaveCount(0);
    await expect(page.getByRole('tablist')).toHaveCount(0);
    const side = await box(page, '[data-testid=sidebar]');
    expect(side).toEqual({x: 0, y: 0, w: phone ? RAIL : PANEL, h: size.height});
    const main = await box(page, 'main');
    expect(main.x).toBe(side.w);
    expect(main.y).toBe(0);
    expect(main.w).toBe(size.width - side.w);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(size.width);

    // the places lead where the tabs led, with their addresses, and say which one is open
    await expect(place(page, 'dashboard')).toHaveAttribute('aria-current', 'page');
    for (const [id, hash] of [['areas', '#/areas'], ['sensors', '#/sensors/garage'], ['outputs', '#/outputs/garage'], ['log', '#/log'], ['dashboard', '#/dashboard']] as const) {
        await place(page, id).click();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        await expect(place(page, id)).toHaveAttribute('aria-current', 'page');
        await expect.poll(() => page.evaluate(() => location.hash)).toBe(hash);
        // (the panel never moves the page: the same boxes on every place)
        expect(await box(page, '[data-testid=sidebar]')).toEqual(side);
    }
    await expect(place(page, 'areas')).toHaveAttribute('href', '#/areas');
});

test('an alarm that is not acknowledged stands first in the panel\'s foot and moves nothing', async ({page}) => {
    await page.goto('./#/log');
    await expect(page.getByTestId('page-log')).toBeVisible();
    await expect(alarmCount(page)).toHaveCount(0);
    const before = {help: await box(page, '[data-action=help]'), log: await box(page, '[data-nav=log]'), side: await box(page, '[data-testid=sidebar]')};
    await report(SMOKE, 1);
    await expect(alarmCount(page)).toBeVisible();
    await expectAlarms(page, '1 alarm');
    expect({help: await box(page, '[data-action=help]'), log: await box(page, '[data-nav=log]'), side: await box(page, '[data-testid=sidebar]')}).toEqual(before);
    const alarm = await box(page, '[data-action=alarms]');
    expect(alarm.y + alarm.h).toBeLessThanOrEqual(before.help.y);
    // it leads to the dashboard, where the alarm is
    await alarmCount(page).click();
    await expect(page.getByTestId('page-dashboard')).toBeVisible();
    await report(SMOKE, 0);
    await api('POST', 'areas/haus/acknowledge');
    await expect(alarmCount(page)).toHaveCount(0);
});

test('folded, the panel is a rail of icons, and stays so after a reload', async ({page}, info) => {
    test.skip(isPhone(info.project.name), 'at a phone\'s width the panel is the rail anyway');
    await page.goto('./#/areas');
    await expect(page.getByTestId('page-areas')).toBeVisible();
    const before = await box(page, '[data-nav=sensors]');
    await page.getByTestId('sidebar-toggle').click();
    await expect.poll(async () => (await box(page, '[data-testid=sidebar]')).w).toBe(RAIL);
    const folded = await box(page, '[data-nav=sensors]');
    expect([folded.y, folded.h]).toEqual([before.y, before.h]);
    await expect(place(page, 'sensors')).toHaveAttribute('aria-label', 'Sensors');
    expect((await box(page, 'main')).x).toBe(RAIL);
    await page.reload();
    await expect(page.getByTestId('page-areas')).toBeVisible();
    expect((await box(page, '[data-testid=sidebar]')).w).toBe(RAIL);
    await place(page, 'log').click();
    await expect(page.getByTestId('page-log')).toBeVisible();
    await page.getByTestId('sidebar-toggle').click();
    await expect.poll(async () => (await box(page, '[data-testid=sidebar]')).w).toBe(PANEL);
    await page.reload();
    await expect(page.getByTestId('page-log')).toBeVisible();
    expect((await box(page, '[data-testid=sidebar]')).w).toBe(PANEL);
});

test('at a phone\'s width the panel opens over the page and a choice closes it', async ({page}, info) => {
    test.skip(!isPhone(info.project.name), 'the drawer is the phone\'s');
    await page.goto('./');
    await expect(page.getByTestId('page-dashboard')).toBeVisible();
    const main = await box(page, 'main');
    await page.getByTestId('sidebar-toggle').click();
    await expect(page.getByTestId('sidebar-scrim')).toBeVisible();
    await expect(page.getByRole('heading', {level: 1, name: 'Alarm'})).toBeVisible();
    await expect(place(page, 'sensors')).toContainText('Sensors');
    // the page keeps its box under the drawer
    expect(await box(page, 'main')).toEqual(main);
    await place(page, 'sensors').click();
    await expect(page.getByTestId('page-sensors')).toBeVisible();
    await expect(page.getByTestId('sidebar-scrim')).toHaveCount(0);
    expect((await box(page, '[data-testid=sidebar-panel]')).w).toBe(RAIL);
});

test('in a frame, as the system\'s shell shows it, the panel is the frame\'s left edge - no second bar', async ({page}) => {
    // the shell: its own bar on top, the addon's page in a frame under it
    await page.setContent(`<body style="margin:0"><div id="shellbar" style="height:36px;background:#ddd"></div><iframe id="f" src="${test.info().project.use.baseURL}?theme=light&lang=de#/log" style="display:block;width:100%;height:600px;border:0"></iframe></body>`);
    const frame = page.frameLocator('#f');
    await expect(frame.getByTestId('page-log')).toBeVisible();
    await expect(frame.getByTestId('header')).toHaveCount(0);
    const inner = page.frames()[1]!;
    const side = await inner.evaluate(() => {
        const r = document.querySelector('[data-testid=sidebar]')!.getBoundingClientRect();
        return {x: r.x, y: r.y, h: r.height, frame: window.innerHeight};
    });
    expect(side.x).toBe(0);
    expect(side.y).toBe(0);
    expect(side.h).toBe(side.frame);
    await expect(place(frame, 'log')).toHaveAttribute('aria-current', 'page');
    await place(frame, 'dashboard').click();
    await expect(frame.getByTestId('page-dashboard')).toBeVisible();
    expect(await inner.evaluate(() => location.hash)).toBe('#/dashboard');
});
