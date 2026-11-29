import {expect, test} from '@playwright/test';

import {card, overview, quiet, report, restore, WINDOW} from './house.js';

// The interface "Alarm": an area is a device that other software switches. Here a client speaks
// to the interface's own port, as the system's lite-rpc does, and the page shows what it did.
// One switch of the area decides: without it the client neither arms nor disarms; with it, it
// arms - never over an open window - and disarms. The log names it.

const RPC = 'http://127.0.0.1:19311/';

const xml = (v: string | number | boolean) => (typeof v === 'string' ? `<string>${v}</string>` : typeof v === 'boolean' ? `<boolean>${v ? 1 : 0}</boolean>` : `<i4>${v}</i4>`);

/** One XML-RPC call; answers the body as text. */
async function call(method: string, ...params: (string | number | boolean)[]): Promise<string> {
    const body = `<?xml version="1.0"?><methodCall><methodName>${method}</methodName><params>${params.map((p) => `<param><value>${xml(p)}</value></param>`).join('')}</params></methodCall>`;
    return (await fetch(RPC, {method: 'POST', headers: {'Content-Type': 'text/xml'}, body})).text();
}

test.beforeEach(restore);
test.afterAll(restore);

test('without the area\'s switch a client of the interface changes nothing; with it, it arms and disarms', async ({page}) => {
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    expect(await call('getValue', 'area-haus:1', 'STATE')).toContain('<i4>0</i4>');
    expect(await call('getValue', 'area-haus:1', 'READY')).toContain('<boolean>1</boolean>');

    // the switch is off, as for every new area: no arming, at neither level
    for (const level of ['FULL', 'PERIMETER']) {
        const refused = await call('setValue', 'area-haus:1', 'ARM', level);
        expect(refused).toContain('<fault>');
        expect(refused).toContain('not allowed for this source');
    }
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    expect((await overview()).areas.find((a) => a.key === 'haus')!.status).toBe('DISARMED');
    // armed on the page: the client sees it, and may not disarm, silence or acknowledge
    await haus.getByTestId('arm-perimeter').click();
    await expect(haus.getByTestId('status')).toHaveText('Perimeter');
    expect(await call('getValue', 'area-haus:1', 'STATE')).toContain('<i4>2</i4>');
    expect(await call('setValue', 'area-haus:1', 'ARM', 0)).toContain('not allowed for this source');
    expect(await call('setValue', 'area-haus:1', 'SILENCE', true)).toContain('not allowed for this source');
    expect(await call('setValue', 'area-haus:1', 'ACKNOWLEDGE', true)).toContain('not allowed for this source');
    await expect(haus.getByTestId('status')).toHaveText('Perimeter');
    await haus.getByTestId('disarm').click();
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');

    // the switch, on the Areas page: "Allow arming and disarming over lite-rpc", with its ?-link
    await page.goto('./#/areas');
    await page.getByTestId('area-row-haus').getByTestId('area-edit').click();
    const dialog = page.getByTestId('area-dialog');
    const rpc = dialog.getByTestId('area-rpc');
    await expect(rpc).not.toBeChecked();
    await expect(dialog.locator('label:has([data-testid="area-rpc"])')).toContainText('Allow arming and disarming over lite-rpc');
    await expect(dialog.locator('label:has([data-testid="area-rpc"])').locator('a[href$="#interface"]')).toHaveCount(1);
    await rpc.check();
    await dialog.getByTestId('area-save').click();
    await expect(dialog).toBeHidden();
    expect((await overview()).areas.find((a) => a.key === 'haus')!.config).toMatchObject({rpc_may_arm: true});

    // now the client arms - but not over an open window: the answer names it
    await page.goto('./');
    await report(WINDOW, 1);
    await expect(haus.getByTestId('readiness')).toContainText('Not ready');
    const refused = await call('setValue', 'area-haus:1', 'ARM', 'FULL');
    expect(refused).toContain('<fault>');
    expect(refused).toContain('not ready: Fenster Küche (open)');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    await report(WINDOW, 0);
    await expect(haus.getByTestId('readiness')).toHaveText('Ready');
    // armed at perimeter: the page follows at once
    expect(await call('setValue', 'area-haus:1', 'ARM', 'PERIMETER')).not.toContain('<fault>');
    await expect(haus.getByTestId('status')).toHaveText('Perimeter');
    expect(await call('getValue', 'area-haus:1', 'STATE')).toContain('<i4>2</i4>');
    // ... and disarms
    expect(await call('setValue', 'area-haus:1', 'ARM', 0)).not.toContain('<fault>');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');

    await page.goto('./#/log/haus');
    const list = page.getByTestId('log-list');
    await expect(list).toContainText('Full protection refused: not allowed for this source');
    await expect(list).toContainText('Disarming refused: not allowed for this source');
    await expect(list).toContainText('Full protection refused - not ready: Fenster Küche');
    await expect(list.locator('.hmm-tr', {hasText: 'Armed: Perimeter'}).first().getByTestId('log-who')).toHaveText('interface client lite-rpc');
    await quiet();
});

test('a panic alarm can be raised over the interface without the switch', async ({page}) => {
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    expect(await call('setValue', 'area-haus:1', 'PANIC', true)).not.toContain('<fault>');
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    // the client cannot take it away again; a person can
    expect(await call('setValue', 'area-haus:1', 'SILENCE', true)).toContain('not allowed for this source');
    await expect(haus.getByTestId('status')).toHaveText('Alarm');
    await quiet();
});
