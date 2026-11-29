<script lang="ts">
    // The areas: each with its times and switches, created, changed and removed here. At most
    // eight; an area is removed only while it is disarmed.
    import {Dialog} from 'occulite-ui';
    import {t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import NotifyCard from './NotifyCard.svelte';
    import {checkArea, cloneArea, LIMITS, newArea, newPrealarm, span, statusLabel, toneOf, type Area, type AreaConfig, type Overview, type SaveResult} from './model.js';

    let {overview, onsave, onremove}: {overview: Overview; onsave: (cfg: AreaConfig, create: boolean) => Promise<SaveResult>; onremove: (key: string) => Promise<string>} = $props();

    const admin = $derived(overview.rights === 'admin');
    const full = $derived(overview.areas.length >= overview.max_areas);

    // the form: an area's settings, the light duration in minutes
    let form = $state<AreaConfig | null>(null);
    let creating = $state(false);
    let lightMinutes = $state(60);
    let saving = $state(false);
    let error = $state('');
    let tried = $state(false);
    const others = $derived(overview.areas.filter((a) => a.key !== form?.key).map((a) => a.name));
    const bad = $derived(form ? checkArea({...form, light_duration: lightMinutes * 60}, others, t) : {});
    const show = (field: string) => (tried ? (bad[field] ?? '') : '');

    function open(area: Area | null) {
        form = area ? cloneArea(area.config) : newArea();
        // (a file of before the pre-alarm: its defaults)
        form.prealarm ??= newPrealarm();
        creating = area === null;
        lightMinutes = Math.round(form.light_duration / 60);
        error = '';
        tried = false;
    }

    async function submit() {
        if (!form) return;
        tried = true;
        if (Object.keys(bad).length > 0) return;
        saving = true;
        const out = await onsave({...form, name: form.name.trim(), light_duration: lightMinutes * 60}, creating);
        saving = false;
        if (out.error) error = out.error;
        else form = null;
    }

    let removing = $state<Area | null>(null);
    let removeError = $state('');
    async function remove() {
        if (!removing) return;
        removeError = await onremove(removing.key);
        if (!removeError) removing = null;
    }
</script>

<section class="alm-section" data-testid="areas">
    <div class="alm-section-head">
        <h2>{t('Areas')}</h2>
        <HelpLink topic="areas" />
        <span class="alm-spacer"></span>
        {#if admin}
            <span class="alm-muted" data-testid="area-count">{t('{n} of {max}', {n: overview.areas.length, max: overview.max_areas})}</span>
            <button class="hmm-button alm-primary alm-iconbutton" disabled={full} title={full ? t('A system has at most {n} areas.', {n: overview.max_areas}) : ''} onclick={() => open(null)} data-testid="area-new">
                <Icon name="plus" />{t('New area')}
            </button>
        {/if}
    </div>
    {#if !admin}<p class="alm-notice" data-testid="areas-read-only">{t('Only an administrator changes the areas.')}</p>{/if}
    {#if overview.areas.length === 0}
        <p class="alm-muted" data-testid="areas-none">{t('There is no area yet. An area is a part of the house that is armed and disarmed as one.')}</p>
    {/if}
    <div class="alm-arealist">
        {#each overview.areas as a (a.key)}
            <article class="alm-arearow" data-testid="area-row-{a.key}">
                <div class="alm-arearow-main">
                    <h3 title={a.name}>{a.name}</h3>
                    <span class="alm-pill" data-tone={toneOf(a.status)} data-testid="area-status">{statusLabel(a.status, t)}</span>
                </div>
                <dl class="alm-facts">
                    <div><dt>{t('Sensors')}</dt><dd><a href="#/sensors/{encodeURIComponent(a.key)}">{a.config.sensors.length}</a></dd></div>
                    <div><dt>{t('Outputs')}</dt><dd><a href="#/outputs/{encodeURIComponent(a.key)}">{a.config.outputs.length}</a></dd></div>
                    <div><dt>{t('Exit delay')}</dt><dd>{span(a.config.exit_delay.perimeter, t)} / {span(a.config.exit_delay.full, t)}</dd></div>
                    <div><dt>{t('Entry delay')}</dt><dd>{span(a.config.entry_delay, t)}</dd></div>
                    <div><dt>{t('Alarm duration')}</dt><dd>{span(a.config.alarm_duration, t)}</dd></div>
                    <div><dt>{t('Silent alarm')}</dt><dd>{a.config.silent ? t('yes') : t('no')}</dd></div>
                </dl>
                {#if admin}
                    <div class="alm-rowactions">
                        <button class="hmm-button alm-iconbutton" onclick={() => open(a)} data-testid="area-edit"><Icon name="edit" />{t('Edit')}</button>
                        <button class="hmm-button alm-iconbutton" disabled={a.status !== 'DISARMED'} title={a.status !== 'DISARMED' ? t('An area is removed only while it is disarmed.') : ''} onclick={() => { removing = a; removeError = ''; }} data-testid="area-delete">
                            <Icon name="trash" />{t('Remove')}
                        </button>
                    </div>
                {/if}
            </article>
        {/each}
    </div>
</section>

<NotifyCard {overview} />

<Dialog open={form !== null} title={creating ? t('New area') : t('Edit the area')} width="min(36rem, calc(100vw - 24px))" minWidth={280} movable={false} onclose={() => (form = null)} testId="area-dialog">
    {#if form}
        <form class="alm-form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
            {#if error}<p class="alm-error alm-span" role="alert" data-testid="area-error">{error}</p>{/if}
            <label for="area-name">{t('Name')}</label>
            <div class="alm-field">
                <input id="area-name" class="hmm-input" type="text" maxlength={LIMITS.name} bind:value={form.name} placeholder={t('House')} data-testid="area-name" />
                <span class="alm-fielderror" data-testid="area-name-error">{show('name')}</span>
            </div>

            <h3 class="alm-span">{t('Times')} <HelpLink topic="area-times" /></h3>
            <label for="area-exit-perimeter">{t('Exit delay, perimeter')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-exit-perimeter" class="hmm-input" type="number" min="0" max={LIMITS.delay} step="1" bind:value={form.exit_delay.perimeter} data-testid="area-exit-perimeter" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{show('exit_perimeter')}</span></div>
            <label for="area-exit-full">{t('Exit delay, full protection')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-exit-full" class="hmm-input" type="number" min="0" max={LIMITS.delay} step="1" bind:value={form.exit_delay.full} data-testid="area-exit-full" /><span>{t('seconds')}</span></span><span class="alm-fielderror" data-testid="area-exit-full-error">{show('exit_full')}</span></div>
            <label for="area-entry">{t('Entry delay')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-entry" class="hmm-input" type="number" min="0" max={LIMITS.delay} step="1" bind:value={form.entry_delay} data-testid="area-entry" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{show('entry_delay')}</span></div>
            <label for="area-alarm">{t('Alarm duration')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-alarm" class="hmm-input" type="number" min={LIMITS.alarmMin} max={LIMITS.alarmMax} step="1" bind:value={form.alarm_duration} data-testid="area-alarm" /><span>{t('seconds')}</span></span><span class="alm-fielderror" data-testid="area-alarm-error">{show('alarm_duration')}</span><span class="alm-hint">{t('How long sirens sound. 3 minutes (180 seconds) are usual.')}</span></div>
            <label for="area-light">{t('Light duration')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-light" class="hmm-input" type="number" min="1" max="60" step="1" bind:value={lightMinutes} data-testid="area-light" /><span>{t('minutes')}</span></span><span class="alm-fielderror" data-testid="area-light-error">{show('light_duration')}</span><span class="alm-hint">{t('How long lights and a siren\'s light stay on when nobody disarms.')}</span></div>
            <label for="area-alarms">{t('Alarms per arming')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-alarms" class="hmm-input" type="number" min="1" max={LIMITS.alarmsMax} step="1" bind:value={form.alarms_per_arming} data-testid="area-alarms" /><span>{t('times')}</span></span><span class="alm-fielderror">{show('alarms_per_arming')}</span><span class="alm-hint">{t('How often the outputs start between an arming and the disarm; further activations are only noted.')}</span></div>

            <h3 class="alm-span">{t('Switches')} <HelpLink topic="area-switches" /></h3>
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.silent} data-testid="area-silent" /><span>{t('Silent alarm: intrusion, tamper and panic alarms make no sound (hazard alarms always do)')}</span></label>
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.unreachable_is_alarm} data-testid="area-unreachable" /><span>{t('A watched sensor that becomes unreachable while armed counts as an alarm')}</span></label>
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.rpc_may_arm} data-testid="area-rpc" /><span>{t('Allow arming and disarming over lite-rpc: programs, Node-RED, Home Assistant and MQTT may arm, disarm, silence and acknowledge')} <HelpLink topic="interface" /></span></label>
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.controls_may_bypass} data-testid="area-bypass" /><span>{t('Control devices may arm anyway while sensors are open (the sensors are bypassed)')} <HelpLink topic="controls" /></span></label>

            <h3 class="alm-span">{t('Pre-alarm')} <HelpLink topic="prealarm" /></h3>
            <p class="alm-hint alm-span">{t('While the area is armed at full protection, outdoor sensors and cameras switch the outputs marked "at a pre-alarm" on: lights inside, a chime, an announcement. Never a siren\'s sound.')}</p>
            <label for="area-pre-duration">{t('Pre-alarm duration')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-pre-duration" class="hmm-input" type="number" min={LIMITS.preDurationMin} max={LIMITS.preDurationMax} step="1" bind:value={form.prealarm.duration} data-testid="area-pre-duration" /><span>{t('seconds')}</span></span><span class="alm-fielderror" data-testid="area-pre-duration-error">{show('pre_duration')}</span><span class="alm-hint">{t('How long its outputs are on; never longer than the light duration.')}</span></div>
            <label for="area-pre-cooldown">{t('Pause after a pre-alarm')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-pre-cooldown" class="hmm-input" type="number" min="0" max={LIMITS.cooldownMax} step="1" bind:value={form.prealarm.cooldown} data-testid="area-pre-cooldown" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{show('pre_cooldown')}</span><span class="alm-hint">{t('No new pre-alarm starts for this long after one ended.')}</span></div>
            <label class="alm-check alm-span"><input type="checkbox" bind:checked={form.prealarm.escalate} data-testid="area-pre-escalate" /><span>{t('Becomes an alarm with siren: two different outdoor sensors within the window, or one active for the time below')}</span></label>
            <label for="area-pre-window">{t('Window for two sensors')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-pre-window" class="hmm-input" type="number" min={LIMITS.windowMin} max={LIMITS.windowMax} step="1" disabled={!form.prealarm.escalate} bind:value={form.prealarm.window} data-testid="area-pre-window" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{show('pre_window')}</span></div>
            <label for="area-pre-sustain">{t('One sensor active for')}</label>
            <div class="alm-field"><span class="alm-unitfield"><input id="area-pre-sustain" class="hmm-input" type="number" min="0" max={LIMITS.sustainMax} step="1" disabled={!form.prealarm.escalate} bind:value={form.prealarm.sustain} data-testid="area-pre-sustain" /><span>{t('seconds')}</span></span><span class="alm-fielderror">{show('pre_sustain')}</span><span class="alm-hint">{t('0: one sensor alone never makes an alarm.')}</span></div>
        </form>
    {/if}
    {#snippet buttons()}
        <button class="hmm-button" onclick={() => (form = null)} data-testid="area-cancel">{t('Cancel')}</button>
        <button class="hmm-button alm-primary" disabled={saving} onclick={submit} data-testid="area-save">{t('Save')}</button>
    {/snippet}
</Dialog>

<ConfirmDialog open={removing !== null} title={t('Remove the area?')} confirmLabel={t('Remove')} danger testId="area-remove" onconfirm={remove} onclose={() => (removing = null)}>
    {#if removing}
        <p class="alm-dialog-text">{t('The area {name} with its {sensors} sensors and {outputs} outputs is removed. Its log stays on the system.', {name: removing.name, sensors: removing.config.sensors.length, outputs: removing.config.outputs.length})}</p>
        {#if removeError}<p class="alm-error" role="alert" data-testid="area-remove-error">{removeError}</p>{/if}
    {/if}
</ConfirmDialog>
