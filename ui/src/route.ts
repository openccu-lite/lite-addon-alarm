// The page in the address: the hash names the tab and, where a tab shows one area of several,
// which - `#/sensors/haus` is the sensors of the area "haus". A hash, so neither the system's
// web server nor its shell has to know (the same shape as homematic-manager's and Logic's). A
// reload stays where it was, a link opens it, back and forward walk through what was shown.

/** Where the page is: a tab, and the area it shows there ('' for none, or all). */
export interface Route {
    tab: string;
    item: string;
}

/** The tabs, in the bar's order. The first is the start page. */
export const TABS = ['dashboard', 'areas', 'sensors', 'outputs', 'controls', 'log'] as const;

/** The tabs that can name an area after them. */
const WITH_ITEM = ['sensors', 'outputs', 'controls', 'log'];

export const START: Route = {tab: 'dashboard', item: ''};

function decode(part: string): string {
    try {
        return decodeURIComponent(part);
    } catch {
        return '';
    }
}

/** The route a hash such as `#/log`, `#log` or `#/sensors/haus` names, or null for none the page has. */
export function parseRoute(hash: string): Route | null {
    const [tab = '', item = ''] = hash.replace(/^#\/?/, '').replace(/\?.*$/, '').split('/');
    if (!(TABS as readonly string[]).includes(tab)) return null;
    return {tab, item: WITH_ITEM.includes(tab) ? decode(item) : ''};
}

/** The hash for a route. */
export function routeHash(route: Route): string {
    return `#/${route.tab}` + (route.item && WITH_ITEM.includes(route.tab) ? '/' + encodeURIComponent(route.item) : '');
}

export const sameRoute = (a: Route, b: Route) => routeHash(a) === routeHash(b);
