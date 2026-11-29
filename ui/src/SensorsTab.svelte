<script lang="ts">
    // The sensors of an area: what each is, at which levels it is watched, its live state and
    // when it last became active - walk through the house and watch that column: the walk test.
    import {DataTable, Dialog} from 'occulite-ui';
    import type {DataTableColumn} from 'occulite-ui/table';
    import {i18n, t} from 'occulite-ui/i18n';

    import AreaSwitch from './AreaSwitch.svelte';
    import ChannelPicker from './ChannelPicker.svelte';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import {
        activeText,
        ago,
        alwaysKind,
        channelOf,
        clock,
        cloneArea,
        defaultLevels,
        fitSensor,
        parseActive,
        pickArea,
        problemAt,
        SENSOR_KINDS,
        sensorByHand,
        sensorFromProposal,
        sensorKindLabel,
        sensorOptions,
        sensorState,
        sensorTakenByControl,
        type Area,
        type AreaConfig,
        type Candidate,
        type Device,
        type Overview,
        type SaveResult,
        type SensorConfig,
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

    // the dialog: first the picker, then the sensor's settings
    let picking = $state(false);
    let form = $state<SensorConfig | null>(null);
    let editing = $state('');
    let proposals = $state<Candidate | null>(null);
    let active = $state('');
    let manual = $state('');
    let result = $state<SaveResult | null>(null);
    let saving = $state(false);

    function add() {
        picking = true;
        form = null;
        editing = '';
        proposals = null;
        manual = '';
        result = null;
        onloaddevices();
    }
    function pick(c: Candidate) {
        proposals = c;
        form = sensorFromProposal(c.channel, c.name, c.sensors[0]!);
        active = activeText(form.active);
        picking = false;
    }
    function byHand() {
        const dp = manual.trim();
        if (!dp) return;
        proposals = null;
        form = sensorByHand(dp);
        active = '';
        picking = false;
    }
    function edit(s: SensorConfig) {
        form = {...s, levels: [...s.levels], active: [...s.active]};
        active = activeText(s.active);
        editing = s.datapoint;
        proposals = null;
        result = null;
    }
    function setKind(kind: string) {
        if (!form) return;
        form = fitSensor({...form, kind, levels: alwaysKind(kind) ? [] : form.levels.length ? form.levels : defaultLevels(kind)});
    }
    function setProposal(datapoint: string) {
        const p = proposals?.sensors.find((x) => x.datapoint === datapoint);
        if (!form || !proposals || !p) return;
        form = {...sensorFromProposal(proposals.channel, form.name, p)};
        active = activeText(form.active);
    }
    function toggleLevel(level: string, on: boolean) {
        if (!form) return;
        const levels = ['perimeter', 'full'].filter((l) => (l === level ? on : form!.levels.includes(l)));
        form = {...form, levels};
    }
    const always = $derived(!!form && (form.always || alwaysKind(form.kind)));

    async function submit() {
        if (!form || !shown) return;
        const cfg = cloneArea(shown.config);
        const sensor = fitSensor({...form, name: form.name.trim(), active: parseActive(active)});
        const i = cfg.sensors.findIndex((s) => s.datapoint === editing);
        if (i >= 0) cfg.sensors[i] = sensor;
        else cfg.sensors.push(sensor);
        saving = true;
        result = await onsave(cfg, false);
        saving = false;
        if (!result.error) form = null;
    }

    let removing = $state<SensorConfig | null>(null);
    let removeError = $state('');
    async function remove() {
        if (!removing || !shown) return;
        const cfg = cloneArea(shown.config);
        cfg.sensors = cfg.sensors.filter((s) => s.datapoint !== removing!.datapoint);
        const out = await onsave(cfg, false);
        removeError = out.error ?? '';
        if (!removeError) removing = null;
    }

    // (a key is a sensor or a control device, never both: one press would do two things)
    const taken = (c: Candidate) => (overview.areas.some((a) => a.key === shown?.key && a.config.sensors.some((s) => channelOf(s.datapoint) === c.channel)) ? t('is a sensor of this area') : sensorTakenByControl(overview.areas, c.channel, t));
    const configOf = (datapoint: string) => shown?.config.sensors.find((s) => s.datapoint === datapoint);

    // The list is homematic-manager's table (the kit's DataTable): each column has its width, so
    // nothing moves when a state changes or the list is sorted; what a cell shows is drawn below,
    // what it sorts and is searched by is said here.
    type Row = Area['sensors'][number];
    const levelMark = (s: Row, level: string) => (alwaysKind(s.kind) || configOf(s.datapoint)?.always ? '∞' : configOf(s.datapoint)?.levels.includes(level) ? '✓' : '');
    // (the state stands beside the name: at a phone's width the two are what is seen first)
    const columns = $derived<DataTableColumn<Row>[]>([
        {key: 'name', label: t('Name'), width: 190, minWidth: 110, value: (s) => s.label},
        {key: 'state', label: t('State'), width: 196, fixed: true, value: (s) => sensorState(s, t).text},
        {key: 'kind', label: t('Kind'), width: 90, fixed: true, value: (s) => sensorKindLabel(s.kind, t)},
        {key: 'perimeter', label: t('Perimeter'), width: 84, fixed: true, align: 'center', value: (s) => levelMark(s, 'perimeter'), emptyLast: true},
        {key: 'full', label: t('Full protection'), width: 84, fixed: true, align: 'center', value: (s) => levelMark(s, 'full'), emptyLast: true},
        {key: 'options', label: t('Options'), width: 200, minWidth: 90, value: (s) => sensorOptions(configOf(s.datapoint), t).join(', '), emptyLast: true},
        {key: 'last', label: t('Last activation'), width: 112, fixed: true, value: (s) => (s.last_active ? ago(s.last_active, now, t) : ''), sortValue: (s) => (s.last_active ? Date.parse(s.last_active) : ''), emptyLast: true},
        {key: 'datapoint', label: t('Datapoint'), width: 240, minWidth: 90, value: (s) => s.datapoint},
        ...(admin ? [{key: 'actions', label: '', width: 72, fixed: true, align: 'right' as const, sortable: false, filterable: false}] : []),
    ]);

</script>

<section class="alm-section" data-testid="sensors">
    <div class="alm-section-head">
        <h2>{t('Sensors')}</h2>
        <HelpLink topic="sensors" />
        <span class="alm-spacer"></span>
        {#if admin && shown}
            <button class="hmm-button alm-primary alm-iconbutton" onclick={add} data-testid="sensor-add"><Icon name="plus" />{t('Add a sensor')}</button>
        {/if}
    </div>
    {#if !shown}
        <p class="alm-muted" data-testid="sensors-no-area">{t('There is no area yet: set one up on the Areas page first.')}</p>
    {:else}
        <AreaSwitch areas={overview.areas} active={shown.key} onselect={(k) => (area = k)} />
        <p class="alm-muted alm-walk">{t('Walk test: open a door or walk past a detector and watch "Last activation".')} <HelpLink topic="walk-test" /></p>
        {#if shown.sensors.length === 0}
            <p class="alm-muted" data-testid="sensors-none">{t('This area has no sensor yet.')}</p>
        {:else}
            <div class="alm-tablebox">
                <DataTable rows={shown.sensors} {columns} getId={(s) => s.datapoint} overscan={shown.sensors.length} columnFilterRow={false} searchBox searchLabel={t('Search…')}
                    caption={t('Sensors')} countText={t('{n} sensors', {n: shown.sensors.length}, shown.sensors.length)} noMatchText={t('No sensor matches the search.')}
                    rowTestId={(s) => 'sensor-' + s.datapoint} testId="sensor-table">
                    {#snippet cell(s, column)}
                        {@const cfg = configOf(s.datapoint)}
                        {#if column.key === 'name'}
                            <span class="alm-cut alm-cell-main" title={s.system_name && s.system_name !== s.label ? s.label + ' · ' + s.system_name : s.label}>{s.label}</span>
                        {:else if column.key === 'datapoint'}
                            <span class="alm-cut alm-cell-sub" title={s.datapoint}>{s.datapoint}</span>
                        {:else if column.key === 'kind'}
                            <span class="alm-cut">{sensorKindLabel(s.kind, t)}</span>
                        {:else if column.key === 'state'}
                            {@const state = sensorState(s, t)}
                            <span class="alm-statecell">
                                <span class="alm-pill" data-look={state.look} title={state.text} data-testid="sensor-state">{state.text}</span>
                                <span class="alm-flags">
                                    <span class="alm-flag" class:alm-flag-on={s.low_battery} title={s.low_battery ? t('battery low') : ''}><Icon name="battery" size={15} /></span>
                                    <span class="alm-flag" class:alm-flag-on={s.bypassed} title={s.bypassed ? t('bypassed') : ''} data-testid="sensor-bypassed"><Icon name="eye" size={15} /></span>
                                </span>
                            </span>
                        {:else if column.key === 'perimeter' || column.key === 'full'}
                            {#if alwaysKind(s.kind) || cfg?.always}<span class="alm-always" title={t('always active')}>∞</span>{:else if cfg?.levels.includes(column.key)}<Icon name="check" />{:else}<span class="alm-dash-mark">–</span>{/if}
                        {:else if column.key === 'options'}
                            <span class="alm-options" title={sensorOptions(cfg, t).join(', ')}>
                                {#each sensorOptions(cfg, t) as option (option)}<span class="alm-tag">{option}</span>{/each}
                            </span>
                        {:else if column.key === 'last'}
                            <span class="alm-cut alm-last" title={clock(s.last_active, i18n.language, now)} data-testid="sensor-last">{s.last_active ? ago(s.last_active, now, t) : '–'}</span>
                        {:else}
                            <span class="alm-rowbuttons">
                                <button class="hmm-button alm-square" title={t('Edit')} aria-label={t('Edit')} onclick={() => cfg && edit(cfg)} data-testid="sensor-edit"><Icon name="edit" /></button>
                                <button class="hmm-button alm-square" title={t('Remove')} aria-label={t('Remove')} onclick={() => { removing = cfg ?? null; removeError = ''; }} data-testid="sensor-delete"><Icon name="trash" /></button>
                            </span>
                        {/if}
                    {/snippet}
                </DataTable>
            </div>
        {/if}
    {/if}
</section>

<Dialog open={picking} title={t('Add a sensor')} width="min(40rem, calc(100vw - 24px))" height="min(34rem, calc(100vh - 32px))" minWidth={280} movable={false} onclose={() => (picking = false)} testId="sensor-picker">
    <ChannelPicker {devices} error={devicesError} what="sensor" {taken} onpick={pick} />
    <div class="alm-manual">
        <label for="sensor-manual">{t('Another datapoint')} <HelpLink topic="sensors" /></label>
        <input id="sensor-manual" class="hmm-input" type="text" placeholder="Interface/ADDRESS:1/STATE" bind:value={manual} data-testid="sensor-manual" />
        <button class="hmm-button" disabled={!manual.trim()} onclick={byHand} data-testid="sensor-manual-ok">{t('Use')}</button>
    </div>
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (picking = false)}>{t('Cancel')}</button>
    {/snippet}
</Dialog>

<Dialog open={form !== null} title={editing ? t('Edit the sensor') : t('Add a sensor')} width="min(36rem, calc(100vw - 24px))" minWidth={280} movable={false} onclose={() => (form = null)} testId="sensor-dialog">
    {#if form}
        <form class="alm-form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
            {#if result?.error}<p class="alm-error alm-span" role="alert" data-testid="sensor-error">{problemAt(result, form.datapoint) || result.error}</p>{/if}
            <span class="alm-label">{t('Datapoint')}</span>
            <div class="alm-field">
                {#if proposals && proposals.sensors.length > 1}
                    <select class="hmm-select" value={form.datapoint.slice(proposals.channel.length + 1)} onchange={(e) => setProposal(e.currentTarget.value)} data-testid="sensor-datapoint">
                        {#each proposals.sensors as p (p.datapoint)}<option value={p.datapoint}>{p.datapoint}</option>{/each}
                    </select>
                {/if}
                <code class="alm-code" data-testid="sensor-ref">{form.datapoint}</code>
            </div>
            <label for="sensor-name">{t('Name')}</label>
            <div class="alm-field"><input id="sensor-name" class="hmm-input" type="text" maxlength="80" bind:value={form.name} data-testid="sensor-name" /><span class="alm-hint">{t('What the dashboard and the log call the sensor.')}</span></div>
            <label for="sensor-kind">{t('Kind')} <HelpLink topic="sensor-kinds" /></label>
            <div class="alm-field">
                <select id="sensor-kind" class="hmm-select" value={form.kind} onchange={(e) => setKind(e.currentTarget.value)} data-testid="sensor-kind">
                    {#each SENSOR_KINDS as k (k)}<option value={k}>{sensorKindLabel(k, t)}</option>{/each}
                </select>
            </div>
            <span class="alm-label">{t('Watched at')}</span>
            <div class="alm-field alm-checks">
                <label class="alm-check"><input type="checkbox" checked={form.levels.includes('perimeter')} disabled={always} onchange={(e) => toggleLevel('perimeter', e.currentTarget.checked)} data-testid="sensor-perimeter" /><span>{t('Perimeter')}</span></label>
                <label class="alm-check"><input type="checkbox" checked={form.levels.includes('full')} disabled={always} onchange={(e) => toggleLevel('full', e.currentTarget.checked)} data-testid="sensor-full" /><span>{t('Full protection')}</span></label>
                <span class="alm-hint">{always ? t('Always active: watched whether the area is armed or not.') : ''}</span>
            </div>
            <h3 class="alm-span">{t('Options')} <HelpLink topic="sensor-switches" /></h3>
            <label class="alm-check alm-span"><input type="checkbox" checked={form.entry_delay} disabled={always || form.kind === 'tamper'} onchange={(e) => form && (form = fitSensor({...form, entry_delay: e.currentTarget.checked}))} data-testid="sensor-entry" /><span>{t('With the entry delay: an activation starts the delay instead of the alarm')}</span></label>
            <label class="alm-check alm-span"><input type="checkbox" checked={form.always} disabled={alwaysKind(form.kind)} onchange={(e) => form && (form = fitSensor({...form, always: e.currentTarget.checked, levels: e.currentTarget.checked ? [] : defaultLevels(form.kind)}))} data-testid="sensor-always" /><span>{t('Always active: watched while the area is disarmed too')}</span></label>
            <label class="alm-check alm-span"><input type="checkbox" checked={form.may_be_open} disabled={always || form.kind === 'tamper'} onchange={(e) => form && (form = fitSensor({...form, may_be_open: e.currentTarget.checked}))} data-testid="sensor-open" /><span>{t('May be open when arming: watched from the moment it closes')}</span></label>
            <label class="alm-check alm-span"><input type="checkbox" checked={form.silent} disabled={form.kind !== 'panic'} onchange={(e) => form && (form = fitSensor({...form, silent: e.currentTarget.checked}))} data-testid="sensor-silent" /><span>{t('Silent: the alarm of this panic sensor makes no sound')}</span></label>
            <label for="sensor-active">{t('Active values')}</label>
            <div class="alm-field"><input id="sensor-active" class="hmm-input" type="text" bind:value={active} data-testid="sensor-active" /><span class="alm-hint">{t('The values that count as active, separated by commas. Empty: true, and every number but 0.')}</span></div>
        </form>
    {/if}
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (form = null)} data-testid="sensor-cancel">{t('Cancel')}</button>
        <button class="hmm-button alm-primary" disabled={saving} onclick={submit} data-testid="sensor-save">{t('Save')}</button>
    {/snippet}
</Dialog>

<ConfirmDialog open={removing !== null} title={t('Remove the sensor?')} confirmLabel={t('Remove')} danger testId="sensor-remove" onconfirm={remove} onclose={() => (removing = null)}>
    {#if removing}
        <p class="alm-dialog-text">{t('{name} is no longer watched in this area.', {name: removing.name || removing.datapoint})}</p>
        {#if removeError}<p class="alm-error" role="alert">{removeError}</p>{/if}
    {/if}
</ConfirmDialog>
