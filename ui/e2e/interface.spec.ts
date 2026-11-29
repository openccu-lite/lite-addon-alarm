import {expect, test} from '@playwright/test';

import {card, quiet, report, WINDOW} from './house.js';

// The interface "Alarm": an area is a device that other software switches. Here a client speaks
// to the interface's own port, as the system's lite-rpc does, and the page shows what it did:
// it arms, it does not arm over an open window, it does not disarm - and the log names it.

const RPC = 'http://127.0.0.1:19311/';

const xml = (v: string | number | boolean) => (typeof v === 'string' ? `<string>${v}</string>` : typeof v === 'boolean' ? `<boolean>${v ? 1 : 0}</boolean>` : `<i4>${v}</i4>`);

/** One XML-RPC call; answers the body as text. */
async function call(method: string, ...params: (string | number | boolean)[]): Promise<string> {
    const body = `<?xml version="1.0"?><methodCall><methodName>${method}</methodName><params>${params.map((p) => `<param><value>${xml(p)}</value></param>`).join('')}</params></methodCall>`;
    return (await fetch(RPC, {method: 'POST', headers: {'Content-Type': 'text/xml'}, body})).text();
}

test.beforeEach(quiet);
test.afterAll(quiet);

test('a client of the interface arms, is refused what it may not do, and stands in the log', async ({page}) => {
    await page.goto('./');
    const haus = card(page, 'haus');
    await expect(haus.getByTestId('status')).toHaveText('Disarmed');
    expect(await call('getValue', 'area-haus:1', 'STATE')).toContain('<i4>0</i4>');
    expect(await call('getValue', 'area-haus:1', 'READY')).toContain('<boolean>1</boolean>');

    // not over an open window: the answer names it, the area stays as it is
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
    // the area does not let clients disarm
    expect(await call('setValue', 'area-haus:1', 'ARM', 0)).toContain('not allowed for this source');
    await expect(haus.getByTestId('status')).toHaveText('Perimeter');

    await page.goto('./#/log/haus');
    const list = page.getByTestId('log-list');
    await expect(list).toContainText('Disarming refused: not allowed for this source');
    await expect(list).toContainText('Full protection refused - not ready: Fenster Küche');
    await expect(list.locator('.hmm-tr', {hasText: 'Armed: Perimeter'}).first().getByTestId('log-who')).toHaveText('interface client lite-rpc');
});
