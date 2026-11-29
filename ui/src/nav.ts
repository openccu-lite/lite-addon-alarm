// Which navigation the page has: the panel at the side (the kit's Sidebar) or the bar on top
// (its Header). Both take the same places and the same group; NAVIGATION is the one line that
// chooses. To compare the two on a running system without a build: `?nav=header` or
// `?nav=sidebar` on the page's address, or the same word under `alarm.nav` in the browser's
// storage for this page.

export type Navigation = 'sidebar' | 'header';

/** The navigation of the page. */
export const NAVIGATION: Navigation = 'sidebar';

export const NAV_STORAGE_KEY = 'alarm.nav';
export const NAV_FOLDED_KEY = 'alarm.nav-folded';

const known = (value: string | null | undefined): Navigation | undefined => (value === 'sidebar' || value === 'header' ? value : undefined);

/** The navigation to draw: what the address says, else what the browser was told, else the preset. */
export function navigationOf(search: string, stored: string | null | undefined, preset: Navigation = NAVIGATION): Navigation {
    return known(new URLSearchParams(search).get('nav')) ?? known(stored) ?? preset;
}

/** A value of the browser's storage; nothing where the browser refuses it. */
export function stored(key: string): string | null {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

export function store(key: string, value: string): void {
    try {
        localStorage.setItem(key, value);
    } catch {
        // the choice is lost with the next reload, and nothing else
    }
}
