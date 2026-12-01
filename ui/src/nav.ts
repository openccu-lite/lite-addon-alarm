// The navigation is the kit's Sidebar, a panel at the side that folds to an icon rail; whether it
// is folded is kept in the browser's storage for this page.

export const NAV_FOLDED_KEY = 'alarm.nav-folded';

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
