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
    expect(saved).toMatchObject({name: 'Büro', exit_delay: {perimeter: 0, full: 45}, entry_delay: 20, alarm_duration: 120, light_duration: 600, alarms_per_arming: 5, silent: true, unreachable_is_alarm: true, rpc_may_arm: true, controls_may_bypass: true});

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
    expect((await overview()).areas.find((a) => a.key === 'buero')!.config).toMatchObject({name: 'Büro oben', rpc_may_arm: false});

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

// Messages are the addon Notify's: the page says whether it is installed, and then offers the
// rules that make messages of an area's datapoints - each a link that opens Notify's rule form
// with the rule filled in. (The second daemon of the configuration runs as if Notify were
// installed; Notify itself is not there, the test answers in its place.)
const NOTIFY_BASE = 'http://127.0.0.1:18312/addons/alarm/';
const WRITE = {'X-CCU-Addon-Request': '1', 'Content-Type': 'application/json'};

async function notifyArea(name: string) {
    const res = await fetch(`${NOTIFY_BASE}api/v1/areas`, {method: 'POST', headers: WRITE, body: JSON.stringify({area: {name, exit_delay: {perimeter: 0, full: 30}, entry_delay: 30, alarm_duration: 180, light_duration: 3600, alarms_per_arming: 3, sensors: [], outputs: []}})});
    expect(res.ok).toBeTruthy();
}

async function dropNotifyArea(key: string) {
    await fetch(`${NOTIFY_BASE}api/v1/areas/${key}`, {method: 'DELETE', headers: WRITE});
}

test('the page says how an alarm becomes a message, with and without the addon that sends them', async ({page}) => {
    await page.goto('./#/areas');
    await expect(page.getByTestId('notify-missing')).toContainText('sends no messages itself');
    await expect(page.getByTestId('notify-rules')).toHaveCount(0);
    await expect(page.getByTestId('help-notifications')).toHaveAttribute('href', 'docs/en/#notifications');

    // Notify installed, no area yet: nothing to offer
    await page.goto(`${NOTIFY_BASE}#/areas`);
    await expect(page.getByTestId('notify-installed')).toContainText('Notify is installed');
    await expect(page.getByTestId('notify-no-area')).toBeVisible();
    await expect(page.getByTestId('notify-rules')).toHaveCount(0);

    await notifyArea('Werkstatt');
    try {
        await page.reload();
        await expect(page.getByTestId('notify-open')).toHaveAttribute('href', '/nav/notify/');
        await expect(page.getByTestId('notify-rules').locator('li')).toHaveCount(8);
        await expect(page.getByTestId('notify-rule-alarm')).toContainText('area-werkstatt:1 ALARM is true · priority high · also says when it is over · during the quiet hours too');
        await expect(page.getByTestId('notify-rule-full')).toContainText('STATE is equal to ARMED_FULL · priority normal');
        // one area: nothing to choose
        await expect(page.getByTestId('notify-area')).toHaveCount(0);
        await expect(page.getByTestId('notify-old')).toHaveCount(0);
        // the button is the link Notify's form takes
        const href = (await page.getByTestId('notify-setup-alarm').getAttribute('href'))!;
        expect(href.startsWith('/addons/notify/#rule-new?')).toBeTruthy();
        const q = new URLSearchParams(href.slice(href.indexOf('?') + 1));
        expect(Object.fromEntries(q)).toMatchObject({interface: 'Alarm', address: 'area-werkstatt:1', key: 'ALARM', op: 'true', name: 'Werkstatt: Alarm', priority: 'high', resolved: '1', every_time: '1', ignore_quiet: '1', link: '/nav/alarm/'});
        expect(q.get('label')).toBe('{ALARM_KIND|NONE=Alarm|0=Alarm|INTRUSION=Intrusion|1=Intrusion|TAMPER=Tamper|2=Tamper|PANIC=Panic|3=Panic|HAZARD=Hazard|4=Hazard}: {ALARM_SENSOR|=no sensor named}');
        // nothing reaches out of the window, at a phone's width either
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(page.viewportSize()!.width);
        // on the page by itself the click follows the link: Notify's page, the rule in its address
        await page.route('**/addons/notify/**', (route) => route.fulfill({contentType: 'text/html', body: '<title>Notify</title>'}));
        await page.getByTestId('notify-setup-panic').click();
        await page.waitForURL(/\/addons\/notify\/#rule-new\?/);
        const hash = new URLSearchParams(new URL(page.url()).hash.replace(/^#rule-new\?/, ''));
        expect(Object.fromEntries(hash)).toMatchObject({address: 'area-werkstatt:1', key: 'ALARM_KIND', op: 'eq', value: 'PANIC', name: 'Werkstatt: Panic alarm'});
        expect(await page.evaluate(() => sessionStorage.getItem('notify.rule-new'))).toBeNull();
    } finally {
        await dropNotifyArea('werkstatt');
    }
});

test('inside the system\'s shell a rule is handed to Notify; a Notify that is too old is named', async ({page}) => {
    await notifyArea('Werkstatt');
    await notifyArea('Garage');
    try {
        // the shell: a page of the same origin that frames the addon, and its view of Notify
        let version = '0.2.0';
        await page.route('**/shell', (route) => route.fulfill({contentType: 'text/html', body: '<!doctype html><title>shell</title><body style="margin:0"><iframe src="/addons/alarm/#/areas" style="border:0;width:100vw;height:100vh"></iframe>'}));
        await page.route('**/nav/notify/', (route) => route.fulfill({contentType: 'text/html', body: '<title>Notify in the shell</title>'}));
        await page.route('**/addons/notify/api/v1/health', (route) => route.fulfill({json: {ok: true, version, uptime_s: 1}}));
        await page.goto('http://127.0.0.1:18312/shell');
        const frame = page.frameLocator('iframe');
        // two areas: the rules are for the one chosen
        await expect(frame.getByTestId('notify-rule-alarm')).toContainText('area-garage:1');
        await frame.getByTestId('notify-area').selectOption('werkstatt');
        await expect(frame.getByTestId('notify-rule-alarm')).toContainText('area-werkstatt:1');
        await frame.getByTestId('notify-setup-alarm').click();
        // the shell shows Notify, the rule waits for it in the session storage
        await page.waitForURL('**/nav/notify/');
        const handed = (await page.evaluate(() => sessionStorage.getItem('notify.rule-new')))!;
        expect(handed.startsWith('?')).toBeTruthy();
        expect(Object.fromEntries(new URLSearchParams(handed.slice(1)))).toMatchObject({interface: 'Alarm', address: 'area-werkstatt:1', key: 'ALARM', name: 'Werkstatt: Alarm', every_time: '1'});

        // a Notify from before the rules by link: the page says so, the buttons keep their box
        const box = () => page.getByTestId('notify-setup-alarm').evaluate((e) => [Math.round(e.getBoundingClientRect().width), Math.round(e.getBoundingClientRect().height)]);
        await page.goto(`${NOTIFY_BASE}#/areas`);
        await expect(page.getByTestId('notify-setup-alarm')).toHaveAttribute('href', /rule-new/);
        const before = await box();
        version = '0.1.0';
        await page.reload();
        await expect(page.getByTestId('notify-old')).toContainText('Notify 0.1.0 is installed. The buttons need Notify 0.2.0 or later');
        await expect(page.getByTestId('notify-setup-alarm')).toBeDisabled();
        await expect(page.getByTestId('notify-setup-alarm')).toHaveText('Set up in Notify');
        expect(await box()).toEqual(before);
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(page.viewportSize()!.width);
    } finally {
        await dropNotifyArea('werkstatt');
        await dropNotifyArea('garage');
    }
});
