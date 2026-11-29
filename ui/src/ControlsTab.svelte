<script lang="ts">
    // The control devices of an area: the keys of remotes and wall buttons and the codes of a
    // keypad that arm and disarm it, what each press does, and when each was pressed last - press
    // a key and watch that column. A control device always works: the area's switch for the
    // system's interface is not about it.
    import {DataTable, Dialog} from 'occulite-ui';
    import type {DataTableColumn} from 'occulite-ui/table';
    import {i18n, t} from 'occulite-ui/i18n';

    import AreaSwitch from './AreaSwitch.svelte';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import {
        ago,
        clock,
        cloneArea,
        controlActionLabel,
        controlActions,
        controlCandidates,
        controlsFromCandidate,
        controlState,
        controlTaken,
        pickArea,
        problemAt,
        type Area,
        type AreaConfig,
        type ControlCandidate,
        type ControlConfig,
        type Device,
        type Overview,
        type SaveResult,
    } from './model.js';

    let {
        overview,
        now,
        area = $bindable(),
        devices,
        devicesError,
        onloaddevices,
        onsave,
    }: {
        overview: Overview;
        now: number;
        area: string;
        devices: Device[] | null;
        devicesError: string;
        onloaddevices: () => void;
        onsave: (cfg: AreaConfig, create: boolean) => Promise<SaveResult>;
    } = $props();

    const admin = $derived(overview.rights === 'admin');
    const shown = $derived(pickArea(overview.areas, area));

    // the dialog: first the picker, then what the press does
    let picking = $state(false);
    let query = $state('');
    let manual = $state('');
    let picked = $state<ControlCandidate | null>(null);
    let editing = $state('');
    let name = $state('');
    let action = $state('arm_full');
    let open = $state(false);
    let result = $state<SaveResult | null>(null);
    let saving = $state(false);

    const list = $derived(devices ? controlCandidates(devices, query, t) : []);
    const refs = (c: ControlCandidate) => (c.code ? [c.lock, c.unlock] : [c.press]);
    const why = (c: ControlCandidate) => (shown ? controlTaken(overview.areas, shown.key, refs(c), t) : '');

    function add() {
        picking = true;
        open = false;
        query = '';
        manual = '';
        result = null;
        onloaddevices();
    }
    function pick(c: ControlCandidate) {
        picked = c;
        editing = '';
        name = c.name;
        action = 'arm_full';
        picking = false;
        open = true;
    }
    function byHand() {
        const dp = manual.trim();
        if (!dp) return;
        pick({id: dp, name: '', device: '', rooms: '', code: 0, press: dp, lock: '', unlock: ''});
        action = controlActions(dp)[0]!;
    }
    function edit(c: ControlConfig) {
        picked = null;
        editing = c.datapoint;
        name = c.name;
        action = c.action;
        result = null;
        open = true;
    }
    // what the press can do: a key anything, a keypad's code arms at one of the two levels (its
    // unlock disarms, which nobody chooses)
    const offered = $derived(editing ? controlActions(editing) : picked?.code ? ['arm_full', 'arm_perimeter'] : picked ? controlActions(picked.press) : []);
    const shownRefs = $derived(editing ? [editing] : picked ? refs(picked) : []);

    async function submit() {
        if (!shown) return;
        const cfg = cloneArea(shown.config);
        if (editing) {
            const i = cfg.controls.findIndex((c) => c.datapoint === editing);
            if (i >= 0) cfg.controls[i] = {datapoint: editing, name: name.trim(), action};
        } else if (picked) {
            cfg.controls.push(...controlsFromCandidate(picked, name, action));
        }
        saving = true;
        result = await onsave(cfg, false);
        saving = false;
        if (!result.error) open = false;
    }

    let removing = $state<ControlConfig | null>(null);
    let removeError = $state('');
    async function remove() {
        if (!removing || !shown) return;
        const cfg = cloneArea(shown.config);
        cfg.controls = cfg.controls.filter((c) => c.datapoint !== removing!.datapoint);
        const out = await onsave(cfg, false);
        removeError = out.error ?? '';
        if (!removeError) removing = null;
    }

    const configOf = (datapoint: string) => shown?.config.controls.find((c) => c.datapoint === datapoint);

    // The list is homematic-manager's table (the kit's DataTable): each column has its width, so
    // nothing moves when a key is pressed or the list is sorted.
    type Row = Area['controls'][number];
    const columns = $derived<DataTableColumn<Row>[]>([
        {key: 'name', label: t('Name'), width: 220, minWidth: 110, value: (c) => c.label},
        {key: 'state', label: t('State'), width: 168, fixed: true, value: (c) => controlState(c, t).text},
        {key: 'action', label: t('Action'), width: 130, fixed: true, value: (c) => controlActionLabel(c.action, t)},
        {key: 'last', label: t('Last press'), width: 148, fixed: true, value: (c) => (c.last_press ? ago(c.last_press, now, t) : ''), sortValue: (c) => (c.last_press ? Date.parse(c.last_press) : ''), emptyLast: true},
        {key: 'datapoint', label: t('Datapoint'), width: 280, minWidth: 90, value: (c) => c.datapoint},
        ...(admin ? [{key: 'actions', label: '', width: 72, fixed: true, align: 'right' as const, sortable: false, filterable: false}] : []),
    ]);
</script>

<section class="alm-section" data-testid="controls">
    <div class="alm-section-head">
        <h2>{t('Control devices')}</h2>
        <HelpLink topic="controls" />
        <span class="alm-spacer"></span>
        {#if admin && shown}
            <button class="hmm-button alm-primary alm-iconbutton" onclick={add} data-testid="control-add"><Icon name="plus" />{t('Add a control device')}</button>
        {/if}
    </div>
    {#if !shown}
        <p class="alm-muted" data-testid="controls-no-area">{t('There is no area yet: set one up on the Areas page first.')}</p>
    {:else}
        <AreaSwitch areas={overview.areas} active={shown.key} onselect={(k) => (area = k)} />
        <p class="alm-muted alm-walk">{t('Keys of remotes and wall buttons and the codes of a keypad that arm and disarm this area. They always work, whatever the area allows over the system\'s interface.')}</p>
        {#if shown.controls.length === 0}
            <p class="alm-muted" data-testid="controls-none">{t('This area has no control device yet.')}</p>
        {:else}
            <div class="alm-tablebox">
                <DataTable rows={shown.controls} {columns} getId={(c) => c.datapoint} overscan={shown.controls.length} columnFilterRow={false} searchBox searchLabel={t('Search…')}
                    caption={t('Control devices')} countText={t('{n} control devices', {n: shown.controls.length}, shown.controls.length)} noMatchText={t('No control device matches the search.')}
                    rowTestId={(c) => 'control-' + c.datapoint} testId="control-table">
                    {#snippet cell(c, column)}
                        {@const cfg = configOf(c.datapoint)}
                        {#if column.key === 'name'}
                            <span class="alm-cut alm-cell-main" title={c.system_name && c.system_name !== c.label ? c.label + ' · ' + c.system_name : c.label}>{c.label}</span>
                        {:else if column.key === 'datapoint'}
                            <span class="alm-cut alm-cell-sub" title={c.datapoint}>{c.datapoint}</span>
                        {:else if column.key === 'state'}
                            {@const state = controlState(c, t)}
                            <span class="alm-statecell">
                                <span class="alm-pill" data-look={state.look} title={state.text} data-testid="control-state">{state.text}</span>
                                <span class="alm-flags">
                                    <span class="alm-flag" class:alm-flag-on={c.low_battery} title={c.low_battery ? t('battery low') : ''} data-testid="control-battery"><Icon name="battery" size={15} /></span>
                                </span>
                            </span>
                        {:else if column.key === 'action'}
                            <span class="alm-cut" data-testid="control-action">{controlActionLabel(c.action, t)}</span>
                        {:else if column.key === 'last'}
                            <span class="alm-cut alm-last" title={clock(c.last_press, i18n.language, now)} data-testid="control-last">{c.last_press ? ago(c.last_press, now, t) : '–'}</span>
                        {:else}
                            <span class="alm-rowbuttons">
                                <button class="hmm-button alm-square" title={t('Edit')} aria-label={t('Edit')} onclick={() => cfg && edit(cfg)} data-testid="control-edit"><Icon name="edit" /></button>
                                <button class="hmm-button alm-square" title={t('Remove')} aria-label={t('Remove')} onclick={() => { removing = cfg ?? null; removeError = ''; }} data-testid="control-delete"><Icon name="trash" /></button>
                            </span>
                        {/if}
                    {/snippet}
                </DataTable>
            </div>
        {/if}
    {/if}
</section>

<Dialog open={picking} title={t('Add a control device')} width="min(40rem, calc(100vw - 24px))" height="min(34rem, calc(100vh - 32px))" minWidth={280} movable={false} onclose={() => (picking = false)} testId="control-picker">
    <div class="alm-picker" data-testid="picker">
        <input class="hmm-input alm-picker-search" type="search" placeholder={t('Search…')} bind:value={query} data-testid="picker-search" />
        {#if devicesError}
            <p class="alm-error" role="alert" data-testid="picker-error">{devicesError}</p>
        {:else if !devices}
            <p class="alm-muted">{t('Loading…')}</p>
        {:else}
            <ul class="alm-picker-list">
                {#each list as c (c.id)}
                    <li>
                        <button class="alm-picker-item" disabled={why(c) !== ''} onclick={() => pick(c)} data-testid="pick-{c.id}">
                            <span class="alm-picker-name" title={c.name}>{c.name}</span>
                            <span class="alm-picker-meta" title="{c.device} · {c.id}">{c.device} · {c.code ? t('lock and unlock') : c.id}{c.rooms ? ' · ' + c.rooms : ''}</span>
                            <span class="alm-picker-why">{why(c)}</span>
                        </button>
                    </li>
                {:else}
                    <li class="alm-muted alm-picker-none" data-testid="picker-none">{t('No key and no keypad matches.')}</li>
                {/each}
            </ul>
        {/if}
    </div>
    <div class="alm-manual">
        <label for="control-manual">{t('Another datapoint')} <HelpLink topic="controls" /></label>
        <input id="control-manual" class="hmm-input" type="text" placeholder="Interface/ADDRESS:1/PRESS_SHORT" bind:value={manual} data-testid="control-manual" />
        <button class="hmm-button" disabled={!manual.trim()} onclick={byHand} data-testid="control-manual-ok">{t('Use')}</button>
    </div>
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (picking = false)}>{t('Cancel')}</button>
    {/snippet}
</Dialog>

<Dialog {open} title={editing ? t('Edit the control device') : t('Add a control device')} width="min(36rem, calc(100vw - 24px))" minWidth={280} movable={false} onclose={() => (open = false)} testId="control-dialog">
    {#if open}
        <form class="alm-form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
            {#if result?.error}<p class="alm-error alm-span" role="alert" data-testid="control-error">{shownRefs.map((r) => problemAt(result, r)).find((x) => x) || result.error}</p>{/if}
            <span class="alm-label">{t('Datapoint')}</span>
            <div class="alm-field">
                {#each shownRefs as r (r)}<code class="alm-code" data-testid="control-ref">{r}</code>{/each}
            </div>
            <label for="control-name">{t('Name')}</label>
            <div class="alm-field"><input id="control-name" class="hmm-input" type="text" maxlength="80" bind:value={name} data-testid="control-name" /><span class="alm-hint">{t('What the alarm log calls the control device.')}</span></div>
            <label for="control-action">{picked?.code ? t('Locking arms') : t('Action')} <HelpLink topic={picked?.code || editing.includes('/PRESS_LOCK') || editing.includes('/PRESS_UNLOCK') ? 'keypad' : 'controls'} /></label>
            <div class="alm-field">
                <select id="control-action" class="hmm-select" bind:value={action} disabled={offered.length < 2} data-testid="control-action-select">
                    {#each offered as a (a)}<option value={a}>{controlActionLabel(a, t)}</option>{/each}
                </select>
                <span class="alm-hint" data-testid="control-hint">{picked?.code ? t('The keypad checks the code itself. Locking with this code arms the area at this level, unlocking with it disarms.') : action === 'panic' ? t('A press raises the panic alarm, armed or not.') : ''}</span>
            </div>
        </form>
    {/if}
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (open = false)} data-testid="control-cancel">{t('Cancel')}</button>
        <button class="hmm-button alm-primary" disabled={saving} onclick={submit} data-testid="control-save">{t('Save')}</button>
    {/snippet}
</Dialog>

<ConfirmDialog open={removing !== null} title={t('Remove the control device?')} confirmLabel={t('Remove')} danger testId="control-remove" onconfirm={remove} onclose={() => (removing = null)}>
    {#if removing}
        <p class="alm-dialog-text">{t('{name} no longer arms or disarms this area.', {name: removing.name || removing.datapoint})}</p>
        {#if removeError}<p class="alm-error" role="alert">{removeError}</p>{/if}
    {/if}
</ConfirmDialog>
