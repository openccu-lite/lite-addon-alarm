<script lang="ts">
    // The page: the dashboard, the areas with their sensors and outputs, the alarm log. One
    // answer of the addon holds everything the tabs show; the page asks for the next one with
    // the number of the last and the addon answers when something happened - a state shows on
    // the page as it changes, without the page asking every second.
    import {onMount} from 'svelte';
    import {Header, Notices, Sidebar, ThemeSwitch, type NavAction, type NavItem} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';
    import {NoticesStore} from 'occulite-ui/notices';
    import {cycleTheme, theme} from 'occulite-ui/theme';

    import AreasTab from './AreasTab.svelte';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import ControlsTab from './ControlsTab.svelte';
    import Dashboard from './Dashboard.svelte';
    import HelpLink from './HelpLink.svelte';
    import LogTab from './LogTab.svelte';
    import OutputsTab from './OutputsTab.svelte';
    import SensorsTab from './SensorsTab.svelte';
    import {ApiError, del, get, message, post, put} from './api.js';
    import {docUrl} from './help.js';
    import {iconData} from './icons.js';
    import {NAV_FOLDED_KEY, NAV_STORAGE_KEY, navigationOf, store, stored} from './nav.js';
    import {blockersOf, errorText, levelLabel, openAlarms, reasonLabel, type AreaConfig, type Blocker, type Device, type Overview, type Problem, type SaveResult} from './model.js';
    import {parseRoute, routeHash, sameRoute, START, type Route} from './route.js';

    const notices = new NoticesStore();
    const first = parseRoute(location.hash) ?? START;
    let tab = $state(first.tab);
    let item = $state(first.item);
    let overview = $state<Overview | null>(null);
    let loadError = $state('');
    // the daemon's clock, as far as the page knows it: the countdowns run against it
    let offset = 0;
    let now = $state(Date.now());
    let busy = $state('');

    const say = (e: unknown) => (e instanceof ApiError ? errorText(e.code, e.message, t) : message(e));

    function take(o: Overview) {
        if (overview && o.rev < overview.rev) return;
        offset = Date.parse(o.now) - Date.now();
        now = Date.now() + offset;
        overview = o;
        loadError = '';
    }

    async function refresh() {
        try {
            take(await get<Overview>('api/v1/overview'));
        } catch (e) {
            loadError = say(e);
        }
    }

    onMount(() => {
        // back, forward, a link clicked in the same window, a hash typed into the address
        const onHash = () => show(parseRoute(location.hash) ?? START);
        window.addEventListener('hashchange', onHash);
        window.addEventListener('popstate', onHash);
        const tick = setInterval(() => (now = Date.now() + offset), 200);
        // the loop that follows the addon: ask, and ask again with the number that was seen
        const stop = new AbortController();
        const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
        (async () => {
            while (!stop.signal.aborted) {
                try {
                    take(await get<Overview>(overview ? `api/v1/overview?rev=${overview.rev}&wait=20` : 'api/v1/overview', stop.signal));
                    await pause(150);
                } catch (e) {
                    if (stop.signal.aborted) return;
                    loadError = say(e);
                    await pause(2000);
                }
            }
        })();
        return () => {
            stop.abort();
            clearInterval(tick);
            window.removeEventListener('hashchange', onHash);
            window.removeEventListener('popstate', onHash);
        };
    });

    // --- the commands ---

    // arming over sensors that are not in order asks first, with exactly these sensors
    let anyway = $state<{key: string; level: string; blockers: Blocker[]; changed: boolean} | null>(null);

    async function command(key: string, path: string, body?: unknown): Promise<boolean> {
        busy = key;
        try {
            await post(`api/v1/areas/${encodeURIComponent(key)}/${path}`, body ?? {});
            return true;
        } catch (e) {
            if (e instanceof ApiError && e.code === 'not-ready') throw e;
            notices.push('error', say(e));
            return false;
        } finally {
            busy = '';
            await refresh();
        }
    }

    async function arm(key: string, level: string, list: Blocker[] | null = null) {
        const area = overview?.areas.find((a) => a.key === key);
        const known = area ? blockersOf(area, level) : [];
        if (list === null && known.length > 0) {
            anyway = {key, level, blockers: known, changed: false};
            return;
        }
        try {
            await command(key, 'arm', list === null ? {level} : {level, anyway: true, expect: list.map((b) => b.datapoint)});
            anyway = null;
        } catch (e) {
            // other sensors block by now than the page knew: the question is asked again with them
            const now = ((e as ApiError).body as {blockers?: Blocker[]}).blockers ?? [];
            // (nothing blocks any more: armed without a question)
            if (now.length === 0) return arm(key, level, []);
            anyway = {key, level, blockers: now, changed: list !== null};
        }
    }
    const disarm = (key: string) => command(key, 'disarm');
    const silence = (key: string) => command(key, 'silence');
    const acknowledge = (key: string) => command(key, 'acknowledge');
    const test = async (key: string, channel: string) => {
        if (await command(key, 'test', {channel})) notices.push('info', t('The output is on for 5 seconds.'));
    };

    // --- the areas' files ---

    async function save(cfg: AreaConfig, create: boolean): Promise<SaveResult> {
        try {
            if (create) await post('api/v1/areas', {area: cfg});
            else await put(`api/v1/areas/${encodeURIComponent(cfg.key)}`, {area: cfg});
            await refresh();
            return {};
        } catch (e) {
            const problems = e instanceof ApiError ? ((e.body as {problems?: Problem[]})?.problems ?? []) : [];
            return {error: say(e), problems};
        }
    }

    async function remove(key: string): Promise<string> {
        try {
            await del(`api/v1/areas/${encodeURIComponent(key)}`);
            await refresh();
            return '';
        } catch (e) {
            return say(e);
        }
    }

    // the system's devices, for the pickers: asked for when a picker opens
    let devices = $state<Device[] | null>(null);
    let devicesError = $state('');
    async function loadDevices() {
        devicesError = '';
        try {
            devices = (await get<{devices: Device[]}>(`api/v1/devices?lang=${i18n.language}`)).devices;
        } catch (e) {
            devicesError = say(e);
        }
    }

    // --- where the page is ---

    function go(to: string) {
        if (to !== tab) show({tab: to, item: to === 'log' ? '' : route.item});
    }
    function show(to: Route) {
        if (sameRoute(to, route)) return;
        tab = to.tab;
        item = to.item;
    }

    // The address follows the page: every step is an entry of the browser's history, so back and
    // forward walk through them and a reload stays. A page opened without a hash keeps its clean
    // address until the first step; an address the page does not know, or an area that is not
    // there (any more), is put right in place.
    // The sensors, the outputs and the control devices are always one area's: the one the address names, else the first.
    const route = $derived.by<Route>(() => {
        if (tab !== 'sensors' && tab !== 'outputs' && tab !== 'controls' && tab !== 'log') return {tab, item: ''};
        if (!overview || overview.areas.some((a) => a.key === item)) return {tab, item};
        return {tab, item: tab === 'log' ? '' : (overview.areas[0]?.key ?? '')};
    });
    let inPlace = !!location.hash && parseRoute(location.hash) === null;
    $effect(() => {
        if (!overview) return;
        const hash = routeHash(route);
        if (location.hash === hash || (!location.hash && sameRoute(route, START))) {
            inPlace = false;
            return;
        }
        const named = parseRoute(location.hash);
        // (in place too: another spelling of the same route - #log for #/log - and an address
        // that names the tab without its area, or with one there is none of)
        const known = overview.areas.some((a) => a.key === named?.item);
        const put = named !== null && (sameRoute(named, route) || (named.tab === route.tab && (named.item === '' ? route.tab !== 'log' : !known)));
        if (inPlace || put) history.replaceState(history.state, '', hash);
        else history.pushState(history.state, '', hash);
        inPlace = false;
    });

    // The navigation: the same places and the same group for the panel at the side and for the
    // bar on top (nav.ts chooses). A place's address is its route, so a place opens in a new tab.
    const navigation = navigationOf(location.search, stored(NAV_STORAGE_KEY));
    let folded = $state(stored(NAV_FOLDED_KEY) === '1');
    const places = $derived<NavItem[]>([
        {id: 'dashboard', label: t('Overview'), icon: iconData('full'), href: routeHash({tab: 'dashboard', item: ''})},
        {id: 'areas', label: t('Areas'), icon: iconData('area'), href: routeHash({tab: 'areas', item: ''})},
        {id: 'sensors', label: t('Sensors'), icon: iconData('sensor'), href: routeHash({tab: 'sensors', item: ''})},
        {id: 'outputs', label: t('Outputs'), icon: iconData('siren'), href: routeHash({tab: 'outputs', item: ''})},
        {id: 'controls', label: t('Control devices'), icon: iconData('key'), href: routeHash({tab: 'controls', item: ''})},
        {id: 'log', label: t('Alarm log'), icon: iconData('log'), href: routeHash({tab: 'log', item: ''})},
    ]);
    const alarms = $derived(openAlarms(overview));
    const version = $derived(overview?.version ?? '');
    // the panel's foot: the alarms that are not acknowledged first (the entry comes and goes, the
    // others keep their place), the guide, the version
    const group = $derived<NavAction[]>([
        ...(alarms > 0 ? [{id: 'alarms', label: t('{n} alarms', {n: alarms}, alarms), title: t('Alarms that are not acknowledged'), icon: iconData('alarm'), badge: alarms, tone: 'danger' as const, onclick: () => go('dashboard')}] : []),
        {id: 'help', label: t('Guide'), title: t('Open the guide'), icon: iconData('help'), href: docUrl(i18n.language, 'overview'), target: '_blank'},
        ...(version ? [{id: 'version', label: t('Version {v}', {v: version})}] : []),
    ]);
</script>

<div class="alm-app" data-navigation={navigation} lang={i18n.language}>
    {#if navigation === 'sidebar'}
        <!-- the panel at the side: inside the system's shell, whose own bar is on top, the page adds no second one -->
        <Sidebar title="Alarm" items={places} bind:active={() => tab, go} navLabel="Alarm" actionItems={group} bind:folded onfoldchange={(f) => store(NAV_FOLDED_KEY, f ? '1' : '0')} testId="sidebar">
            {#snippet foot()}
                {#if !theme.followsShell}<ThemeSwitch theme={theme.choice} onclick={cycleTheme} />{/if}
            {/snippet}
        </Sidebar>
    {:else}
        <!-- the bar is homematic-manager's (the kit's Header): one flat line, the tabs as tall as the bar, the page's own items at the right -->
        <Header title="Alarm" items={places} bind:active={() => tab, go} navLabel="Alarm" testId="header">
            {#snippet actions()}
                <button class="alm-alarm-badge" class:alm-alarm-badge-none={alarms === 0} onclick={() => go('dashboard')} disabled={alarms === 0} title={t('Alarms that are not acknowledged')} data-testid="alarm-badge">
                    {t('{n} alarms', {n: alarms}, alarms)}
                </button>
                {#if version}<span class="hmm-header-text" title={t('Version {v}', {v: version})} data-testid="version">{t('Version {v}', {v: version})}</span>{/if}
                <HelpLink topic="overview" />
                {#if !theme.followsShell}
                    <ThemeSwitch theme={theme.choice} onclick={cycleTheme} />
                {/if}
            {/snippet}
        </Header>
    {/if}
    <div class="alm-body">
    {#if loadError}
        <div class="alm-banner" role="alert" data-testid="load-error">{t('The page could not reach the addon: {error}', {error: loadError})}</div>
    {/if}
    <main class="alm-page" class:alm-tablepage={tab === 'sensors' || tab === 'outputs' || tab === 'controls' || tab === 'log'} data-loaded={overview ? '' : undefined} data-testid="page-{tab}">
        {#if !overview}
            <p class="alm-muted">{t('Loading…')}</p>
        {:else if tab === 'dashboard'}
            <Dashboard {overview} {now} {busy} onarm={(key, level) => arm(key, level)} ondisarm={disarm} onsilence={silence} onacknowledge={acknowledge} />
        {:else if tab === 'areas'}
            <AreasTab {overview} onsave={save} onremove={remove} />
        {:else if tab === 'sensors'}
            <SensorsTab {overview} {now} bind:area={() => route.item, (k) => (item = k)} {devices} {devicesError} onloaddevices={loadDevices} onsave={save} />
        {:else if tab === 'outputs'}
            <OutputsTab {overview} bind:area={() => route.item, (k) => (item = k)} {devices} {devicesError} onloaddevices={loadDevices} onsave={save} ontest={test} {busy} />
        {:else if tab === 'controls'}
            <ControlsTab {overview} {now} bind:area={() => route.item, (k) => (item = k)} {devices} {devicesError} onloaddevices={loadDevices} onsave={save} />
        {:else}
            <LogTab {overview} {now} bind:area={() => route.item, (k) => (item = k)} />
        {/if}
    </main>
    </div>
    <ConfirmDialog
        open={anyway !== null}
        title={t('Arm anyway?')}
        confirmLabel={t('Arm anyway')}
        danger
        testId="arm-anyway"
        onconfirm={() => anyway && arm(anyway.key, anyway.level, anyway.blockers)}
        onclose={() => (anyway = null)}
    >
        {#if anyway}
            {#if anyway.changed}<p class="alm-notice" data-testid="arm-anyway-changed">{t('Meanwhile other sensors are not in order. This is the list now.')}</p>{/if}
            <p class="alm-dialog-text">{t('{level} cannot be armed while these sensors are not in order:', {level: levelLabel(anyway.level, t)})}</p>
            <ul class="alm-blockers" data-testid="arm-anyway-list">
                {#each anyway.blockers as b (b.datapoint)}
                    <li><span class="alm-blocker-name">{b.label}</span><span class="alm-blocker-reason">{reasonLabel(b.reason, t)}</span></li>
                {/each}
            </ul>
            <p class="alm-dialog-text alm-muted">{t('Armed anyway, exactly these sensors are bypassed until the area is disarmed: they raise no alarm. The alarm log names them.')} <HelpLink topic="arm-anyway" /></p>
        {/if}
    </ConfirmDialog>
    <Notices notices={notices.visible} ondismiss={(id) => notices.dismiss(id)} />
</div>
