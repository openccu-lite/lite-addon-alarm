<script lang="ts">
    // The outputs of an area: sirens, lights and switches, what each reacts to, and "Test" -
    // on for five seconds, only while the area is disarmed, with an entry in the log.
    import {DataTable, Dialog} from 'occulite-ui';
    import type {DataTableColumn} from 'occulite-ui/table';
    import {t} from 'occulite-ui/i18n';

    import AreaSwitch from './AreaSwitch.svelte';
    import ChannelPicker from './ChannelPicker.svelte';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import {
        acousticType,
        ALARM_KINDS,
        alarmKindLabel,
        candidates,
        canTest,
        choices,
        cloneArea,
        entryLabel,
        fitOutput,
        MAX_SOUND,
        newOutput,
        outputOptions,
        outputState,
        outputTypeLabel,
        pickArea,
        problemAt,
        type Area,
        type AreaConfig,
        type Candidate,
        type Device,
        type OutputChoice,
        type OutputConfig,
        type Overview,
        type SaveResult,
    } from './model.js';

    let {
        overview,
        area = $bindable(),
        devices,
        devicesError,
        busy,
        onloaddevices,
        onsave,
        ontest,
    }: {
        overview: Overview;
        area: string;
        devices: Device[] | null;
        devicesError: string;
        busy: string;
        onloaddevices: () => void;
        onsave: (cfg: AreaConfig, create: boolean) => Promise<SaveResult>;
        ontest: (key: string, channel: string) => void;
    } = $props();

    const admin = $derived(overview.rights === 'admin');
    const shown = $derived(pickArea(overview.areas, area));
    const testable = $derived(!!shown && canTest(shown));

    let picking = $state(false);
    let form = $state<OutputConfig | null>(null);
    let editing = $state('');
    let choice = $state<OutputChoice | null>(null);
    let level = $state(100);
    // a player's sound file, volume in percent and its own duration in seconds (0: the alarm's)
    let sound = $state(1);
    let volume = $state(50);
    let own = $state(0);
    let result = $state<SaveResult | null>(null);
    let saving = $state(false);

    function add() {
        picking = true;
        form = null;
        editing = '';
        result = null;
        onloaddevices();
    }
    function pick(c: Candidate) {
        choice = c.output;
        form = newOutput(c.channel, c.name, c.output!);
        level = 100;
        sound = 1;
        volume = 50;
        own = 0;
        picking = false;
    }
    function edit(o: OutputConfig) {
        form = {...o, on: [...o.on], values: {...o.values}};
        editing = o.channel;
        level = Math.round(Number(o.values.LEVEL ?? 1) * 100);
        sound = Number(o.values.SOUNDFILE ?? 1);
        volume = Math.round(Number(o.values.LEVEL ?? 0.5) * 100);
        own = Number(o.values.DURATION_VALUE ?? 0);
        result = null;
        // what the channel can be comes from the system's devices; until they are there the form
        // offers what the file says
        choice = null;
        onloaddevices();
    }
    // the tone and light lists of the channel being edited, once the devices are known
    const known = $derived(form && devices ? (candidates(devices, 'output', '').find((c) => c.channel === form!.channel)?.output ?? null) : null);
    const lists = $derived(choice ?? known);
    const types = $derived(lists && lists.types.length ? lists.types : form ? [form.type] : []);

    // the player's numbers, held to what it takes (the system checks them again)
    const lastSound = $derived(Math.min(MAX_SOUND, (lists?.sounds ?? MAX_SOUND + 3) - 3));
    const soundBad = $derived(!Number.isInteger(sound) || sound < 0 || sound > lastSound);
    const volumeBad = $derived(!Number.isInteger(volume) || volume < 1 || volume > 100);
    const ownBad = $derived(!Number.isInteger(own) || own < 0 || own > 600);
    const playerBad = $derived(soundBad || volumeBad || ownBad);
    // a switch or a player sounds at most for the alarm duration: at a pre-alarm too
    const preTooLong = $derived(!!form && !!shown && form.prealarm && acousticType(form.type) && (shown.config.prealarm?.duration ?? 0) > shown.config.alarm_duration);

    function toggleKind(kind: string, on: boolean) {
        if (!form) return;
        form = {...form, on: ALARM_KINDS.filter((k) => (k === kind ? on : form!.on.includes(k)))};
    }
    function setValue(name: string, value: string) {
        if (!form) return;
        const values = {...form.values};
        if (value) values[name] = value;
        else delete values[name];
        form = {...form, values};
    }

    async function submit() {
        if (!form || !shown) return;
        const cfg = cloneArea(shown.config);
        const values = {...form.values};
        if (form.type === 'player') {
            if (playerBad) return;
            values.SOUNDFILE = sound;
            values.LEVEL = volume / 100;
            if (own > 0) values.DURATION_VALUE = own;
            else delete values.DURATION_VALUE;
        } else if (form.type !== 'siren' && lists?.level && level !== 100) values.LEVEL = Math.max(1, Math.min(100, Math.round(level))) / 100;
        else delete values.LEVEL;
        const output = fitOutput({...form, name: form.name.trim(), values});
        const i = cfg.outputs.findIndex((o) => o.channel === editing);
        if (i >= 0) cfg.outputs[i] = output;
        else cfg.outputs.push(output);
        saving = true;
        result = await onsave(cfg, false);
        saving = false;
        if (!result.error) form = null;
    }

    let removing = $state<OutputConfig | null>(null);
    let removeError = $state('');
    async function remove() {
        if (!removing || !shown) return;
        const cfg = cloneArea(shown.config);
        cfg.outputs = cfg.outputs.filter((o) => o.channel !== removing!.channel);
        const out = await onsave(cfg, false);
        removeError = out.error ?? '';
        if (!removeError) removing = null;
    }

    // an output belongs to one area: one area's disarm would stop the other's alarm
    function taken(c: Candidate): string {
        const owner = overview.areas.find((a) => a.config.outputs.some((o) => o.channel === c.channel));
        return owner ? t('is an output of {area}', {area: owner.name}) : '';
    }
    const configOf = (channel: string) => shown?.config.outputs.find((o) => o.channel === channel);

    // the list is homematic-manager's table, as the sensors' is
    type Row = Area['outputs'][number];
    const kinds = (o: Row) => (configOf(o.channel)?.on ?? []).map((k) => alarmKindLabel(k, t));
    const columns = $derived<DataTableColumn<Row>[]>([
        {key: 'name', label: t('Name'), width: 190, minWidth: 124, value: (o) => o.label},
        {key: 'state', label: t('State'), width: 176, fixed: true, value: (o) => outputState(o, t).text},
        {key: 'type', label: t('Type'), width: 90, fixed: true, value: (o) => outputTypeLabel(o.type, t)},
        {key: 'on', label: t('At'), width: 230, minWidth: 110, value: (o) => kinds(o).join(', '), emptyLast: true},
        {key: 'options', label: t('Options'), width: 210, minWidth: 110, value: (o) => outputOptions(configOf(o.channel), t).join(', '), emptyLast: true},
        {key: 'channel', label: t('Channel'), width: 210, minWidth: 110, value: (o) => o.channel},
        ...(admin ? [{key: 'actions', label: '', width: 176, fixed: true, align: 'right' as const, sortable: false, filterable: false}] : []),
    ]);

</script>

<section class="alm-section" data-testid="outputs">
    <div class="alm-section-head">
        <h2>{t('Outputs')}</h2>
        <HelpLink topic="outputs" />
        <span class="alm-spacer"></span>
        {#if admin && shown}
            <button class="hmm-button alm-primary alm-iconbutton" onclick={add} data-testid="output-add"><Icon name="plus" />{t('Add an output')}</button>
        {/if}
    </div>
    {#if !shown}
        <p class="alm-muted" data-testid="outputs-no-area">{t('There is no area yet: set one up on the Areas page first.')}</p>
    {:else}
        <AreaSwitch areas={overview.areas} active={shown.key} onselect={(k) => (area = k)} />
        <p class="alm-muted alm-walk" data-testid="test-note">
            {testable ? t('"Test" switches an output on for 5 seconds and notes it in the alarm log.') : t('Outputs are tested only while the area is disarmed and no alarm is running.')}
            <HelpLink topic="output-test" />
        </p>
        {#if shown.outputs.length === 0}
            <p class="alm-muted" data-testid="outputs-none">{t('This area has no output yet: an alarm shows on the dashboard and in the log only.')}</p>
        {:else}
            <div class="alm-tablebox">
                <DataTable rows={shown.outputs} {columns} getId={(o) => o.channel} overscan={shown.outputs.length} columnFilterRow={false} searchBox searchLabel={t('Search…')}
                    caption={t('Outputs')} countText={t('{n} outputs', {n: shown.outputs.length}, shown.outputs.length)} noMatchText={t('No output matches the search.')}
                    rowTestId={(o) => 'output-' + o.channel} testId="output-table">
                    {#snippet cell(o, column)}
                        {@const cfg = configOf(o.channel)}
                        {#if column.key === 'name'}
                            <span class="alm-cut alm-cell-main" title={o.system_name && o.system_name !== o.label ? o.label + ' · ' + o.system_name : o.label}>{o.label}</span>
                        {:else if column.key === 'channel'}
                            <span class="alm-cut alm-cell-sub" title={o.channel}>{o.channel}</span>
                        {:else if column.key === 'type'}
                            <span class="alm-cut">{outputTypeLabel(o.type, t)}</span>
                        {:else if column.key === 'on'}
                            <span class="alm-options" title={kinds(o).join(', ')}>{#each kinds(o) as k (k)}<span class="alm-tag">{k}</span>{/each}</span>
                        {:else if column.key === 'options'}
                            <span class="alm-options" title={outputOptions(cfg, t).join(', ')}>{#each outputOptions(cfg, t) as option (option)}<span class="alm-tag">{option}</span>{/each}</span>
                        {:else if column.key === 'state'}
                            {@const state = outputState(o, t)}
                            <span class="alm-statecell">
                                <span class="alm-pill" data-look={state.look} title={o.failed || state.text} data-testid="output-state">{state.text}</span>
                                <span class="alm-flags"><span class="alm-flag" class:alm-flag-on={o.low_battery} title={o.low_battery ? t('battery low') : ''}><Icon name="battery" size={15} /></span></span>
                            </span>
                        {:else}
                            <span class="alm-rowbuttons">
                                <button class="hmm-button alm-iconbutton alm-test" disabled={!testable || o.testing || busy === shown.key} title={testable ? t('On for 5 seconds') : t('Outputs are tested only while the area is disarmed and no alarm is running.')} onclick={() => ontest(shown.key, o.channel)} data-testid="output-test">
                                    <Icon name="play" />{t('Test')}
                                </button>
                                <button class="hmm-button alm-square" title={t('Edit')} aria-label={t('Edit')} onclick={() => cfg && edit(cfg)} data-testid="output-edit"><Icon name="edit" /></button>
                                <button class="hmm-button alm-square" title={t('Remove')} aria-label={t('Remove')} onclick={() => { removing = cfg ?? null; removeError = ''; }} data-testid="output-delete"><Icon name="trash" /></button>
                            </span>
                        {/if}
                    {/snippet}
                </DataTable>
            </div>
        {/if}
    {/if}
</section>

<Dialog open={picking} title={t('Add an output')} width="min(40rem, calc(100vw - 24px))" height="min(34rem, calc(100vh - 32px))" minWidth={280} movable={false} onclose={() => (picking = false)} testId="output-picker">
    <ChannelPicker {devices} error={devicesError} what="output" {taken} onpick={pick} />
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (picking = false)}>{t('Cancel')}</button>
    {/snippet}
</Dialog>

<Dialog open={form !== null} title={editing ? t('Edit the output') : t('Add an output')} width="min(36rem, calc(100vw - 24px))" minWidth={280} movable={false} onclose={() => (form = null)} testId="output-dialog">
    {#if form}
        <form class="alm-form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
            {#if result?.error}<p class="alm-error alm-span" role="alert" data-testid="output-error">{problemAt(result, form.channel) || result.error}</p>{/if}
            <span class="alm-label">{t('Channel')}</span>
            <div class="alm-field"><code class="alm-code" data-testid="output-ref">{form.channel}</code></div>
            <label for="output-name">{t('Name')}</label>
            <div class="alm-field"><input id="output-name" class="hmm-input" type="text" maxlength="80" bind:value={form.name} data-testid="output-name" /></div>
            <label for="output-type">{t('Type')}</label>
            <div class="alm-field">
                <select id="output-type" class="hmm-select" value={form.type} onchange={(e) => form && (form = fitOutput({...form, type: e.currentTarget.value}))} data-testid="output-type">
                    {#each types as ty (ty)}<option value={ty}>{outputTypeLabel(ty, t)}</option>{/each}
                </select>
                <span class="alm-hint">{form.type === 'siren' ? t('Sounds for the alarm duration; its light stays on until the disarm.') : form.type === 'light' ? t('On until the disarm, at most for the light duration.') : form.type === 'player' ? t('Plays its sound for the alarm duration, or its own shorter one: never at a silent alarm.') : t('On for the alarm duration, like a siren: never at a silent alarm.')}</span>
            </div>
            <span class="alm-label">{t('At')}</span>
            <div class="alm-field alm-checks">
                {#each ALARM_KINDS as k (k)}
                    <label class="alm-check"><input type="checkbox" checked={form.on.includes(k)} onchange={(e) => toggleKind(k, e.currentTarget.checked)} data-testid="output-on-{k}" /><span>{alarmKindLabel(k, t)}</span></label>
                {/each}
            </div>
            {#if form.type === 'siren'}
                <label for="output-tone">{t('Tone')}</label>
                <div class="alm-field">
                    <select id="output-tone" class="hmm-select" value={String(form.values.ACOUSTIC_ALARM_SELECTION ?? '')} onchange={(e) => setValue('ACOUSTIC_ALARM_SELECTION', e.currentTarget.value)} data-testid="output-tone">
                        <option value="">{t('the usual one (Frequency rising)')}</option>
                        {#each choices(lists?.tones) as v (v)}<option value={v}>{entryLabel(v)}</option>{/each}
                    </select>
                </div>
                <label for="output-light">{t('Light signal')}</label>
                <div class="alm-field">
                    <select id="output-light" class="hmm-select" value={String(form.values.OPTICAL_ALARM_SELECTION ?? '')} onchange={(e) => setValue('OPTICAL_ALARM_SELECTION', e.currentTarget.value)} data-testid="output-light">
                        <option value="">{t('the usual one (Blinking alternately)')}</option>
                        {#each choices(lists?.lights) as v (v)}<option value={v}>{entryLabel(v)}</option>{/each}
                    </select>
                </div>
                <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.confirm} data-testid="output-confirm" /><span>{t('Confirmation tones: the siren\'s own short tones at arming, disarming and during the delays')}</span></label>
            {:else if form.type === 'player'}
                <label for="output-sound">{t('Sound file')}</label>
                <div class="alm-field"><span class="alm-unitfield"><input id="output-sound" class="hmm-input" type="number" min="0" max={lastSound} step="1" bind:value={sound} data-testid="output-sound" /></span><span class="alm-fielderror">{soundBad ? t('A whole number from {min} to {max}.', {min: 0, max: lastSound}) : ''}</span><span class="alm-hint">{t('The number of the file on the player\'s memory card (1 is the first); 0 is its own sound.')}</span></div>
                <label for="output-volume">{t('Volume')}</label>
                <div class="alm-field"><span class="alm-unitfield"><input id="output-volume" class="hmm-input" type="number" min="1" max="100" step="1" bind:value={volume} data-testid="output-volume" /><span>%</span></span><span class="alm-fielderror">{volumeBad ? t('A whole number from {min} to {max}.', {min: 1, max: 100}) : ''}</span></div>
                <label for="output-duration">{t('Duration')}</label>
                <div class="alm-field"><span class="alm-unitfield"><input id="output-duration" class="hmm-input" type="number" min="0" max="600" step="1" bind:value={own} data-testid="output-duration" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{ownBad ? t('A whole number from {min} to {max}.', {min: 0, max: 600}) : ''}</span><span class="alm-hint">{t('0: as long as the alarm sounds. A shorter time plays an announcement once or a few times.')}</span></div>
            {:else if lists?.level}
                <label for="output-level">{t('Brightness')}</label>
                <div class="alm-field"><span class="alm-unitfield"><input id="output-level" class="hmm-input" type="number" min="1" max="100" step="1" bind:value={level} data-testid="output-level" /><span>%</span></span></div>
            {/if}
            {#if !acousticType(form.type)}
                <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.not_when_silent} data-testid="output-not-silent" /><span>{t('Not at a silent alarm: stays dark then (without this its light shows)')}</span></label>
            {/if}
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.prealarm} data-testid="output-prealarm" /><span>{form.type === 'siren' ? t('At a pre-alarm: its light signal only, never its sound') : t('At a pre-alarm too: on for the pre-alarm duration')} <HelpLink topic="prealarm" /></span></label>
            <span class="alm-fielderror alm-span" data-testid="output-prealarm-error">{preTooLong ? t('The area\'s pre-alarm lasts longer than its alarm duration, which is the most a switch or an MP3 player sounds. Shorten the pre-alarm on the Areas page first.') : ''}</span>
        </form>
    {/if}
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (form = null)} data-testid="output-cancel">{t('Cancel')}</button>
        <button class="hmm-button alm-primary" disabled={saving || ((form?.on.length ?? 0) === 0 && !form?.prealarm) || (form?.type === 'player' && playerBad) || preTooLong} onclick={submit} data-testid="output-save">{t('Save')}</button>
    {/snippet}
</Dialog>

<ConfirmDialog open={removing !== null} title={t('Remove the output?')} confirmLabel={t('Remove')} danger testId="output-remove" onconfirm={remove} onclose={() => (removing = null)}>
    {#if removing}
        <p class="alm-dialog-text">{t('{name} is stopped and no longer switched by this area.', {name: removing.name || removing.channel})}</p>
        {#if removeError}<p class="alm-error" role="alert">{removeError}</p>{/if}
    {/if}
</ConfirmDialog>
