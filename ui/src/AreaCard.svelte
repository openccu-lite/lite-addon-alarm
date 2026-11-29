<script lang="ts">
    // One area on the dashboard, built to be read like a wall panel: the state large, with its
    // colour and picture; the readiness; the alarm with the sensor that raised it; and three
    // buttons that are always in the same place. Nothing in the card changes its size with the
    // state: every line has its place whether it has something to say or not.
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import StatusRing from './StatusRing.svelte';
    import {
        activationName,
        alarmKindLabel,
        alarmRuns,
        blockersOf,
        canSilence,
        clock,
        countdown,
        counting,
        fractionLeft,
        furtherActivations,
        levelGloss,
        levelLabel,
        readiness,
        secondsLeft,
        sensorState,
        statusGloss,
        statusLabel,
        toneOf,
        type Area,
    } from './model.js';

    let {
        area,
        now,
        operate,
        busy = false,
        onarm,
        ondisarm,
        onsilence,
        onacknowledge,
    }: {
        area: Area;
        now: number;
        operate: boolean;
        busy?: boolean;
        onarm: (level: string) => void;
        ondisarm: () => void;
        onsilence: () => void;
        onacknowledge: () => void;
    } = $props();

    const tone = $derived(toneOf(area.status));
    const left = $derived(secondsLeft(area.deadline, now));
    const ready = $derived(readiness(area, t));
    const armedAt = $derived(area.status === 'DISARMED' ? '' : area.level);
    // the sensors worth a look, the troubled and open ones first; the line shows what fits
    const noted = $derived(
        area.sensors
            .map((s) => ({s, state: sensorState(s, t)}))
            .filter((x) => x.state.look !== 'quiet' || x.s.bypassed)
            .sort((a, b) => Number(b.state.look === 'trouble') - Number(a.state.look === 'trouble')),
    );
    const memory = $derived(area.alarm);
    const running = $derived(alarmRuns(area));
</script>

<article class="alm-card" data-tone={tone} data-status={area.status} data-testid="area-{area.key}" aria-label={area.name}>
    <header class="alm-card-head">
        <h2 title={area.name}>{area.name}</h2>
        <HelpLink topic="states" />
        <a class="alm-card-count" href="#/sensors/{encodeURIComponent(area.key)}" title={t('Sensors')}>
            <Icon name="sensor" size={14} />{t('{n} sensors', {n: area.sensors.length}, area.sensors.length)}
        </a>
    </header>

    <div class="alm-state" role="status" aria-live="polite">
        <StatusRing {tone} fraction={counting(area) ? fractionLeft(area.deadline, area.delay, now) : null} label={countdown(left)} />
        <div class="alm-state-text">
            <div class="alm-state-word" class:alm-state-word-long={statusLabel(area.status, t).length > 12} data-testid="status">{statusLabel(area.status, t)}</div>
            <div class="alm-state-gloss" title={statusGloss(area, t)}>{statusGloss(area, t)}</div>
        </div>
    </div>
    <div class="alm-ready" class:alm-ready-no={!ready.ready} title={ready.title} data-testid="readiness">
                <span class="alm-dot" aria-hidden="true"></span><span class="alm-ready-text">{ready.text}</span>
    </div>

    <!-- the alarm's place: the running alarm with "silence", then the alarm memory with "acknowledge";
         a pre-alarm that runs; without them the sensors worth a look stand here -->
    <div class="alm-alarm" class:alm-alarm-on={running} class:alm-alarm-memory={!!memory && !running} data-testid="alarm-slot">
        {#if memory}
            <div class="alm-alarm-line">
                <div class="alm-alarm-icon"><Icon name="alarm" size={22} /></div>
                <div class="alm-alarm-text">
                    <div class="alm-alarm-title" data-testid="alarm-title">
                        {running ? t('Alarm') : t('Alarm memory')} · {alarmKindLabel(memory.first.kind, t)}
                    </div>
                    <div class="alm-alarm-what" title={activationName(memory.first, t)} data-testid="alarm-sensor">
                        {activationName(memory.first, t)} · {clock(memory.first.at, i18n.language, now)}{#if furtherActivations(memory) > 0}
                            · {t('+{n} more', {n: furtherActivations(memory)})}{/if}
                    </div>
                </div>
            </div>
            {#if canSilence(area)}
                <button class="alm-alarm-button" disabled={!operate || busy} onclick={onsilence} data-testid="silence"><Icon name="silence" size={18} />{t('Silence siren')}</button>
            {:else}
                <button class="alm-alarm-button" disabled={!operate || busy} onclick={onacknowledge} data-testid="acknowledge"><Icon name="check" size={18} />{t('Acknowledge')}</button>
            {/if}
        {:else if area.prealarm?.running}
            <!-- a pre-alarm: somebody outside while the area is armed at full protection -->
            <div class="alm-alarm-line alm-prealarm" data-testid="prealarm">
                <div class="alm-alarm-icon"><Icon name="eye" size={22} /></div>
                <div class="alm-alarm-text">
                    <div class="alm-alarm-title" data-testid="prealarm-title">{t('Pre-alarm')}</div>
                    <div class="alm-alarm-what" title={area.prealarm.sensor} data-testid="prealarm-sensor">
                        {area.prealarm.sensor} · {clock(area.prealarm.at, i18n.language, now)}{area.prealarm.until ? ' · ' + t('until {time}', {time: clock(area.prealarm.until, i18n.language, now)}) : ''}
                    </div>
                </div>
            </div>
        {:else}
            <div class="alm-noted" data-testid="noted">
                {#each noted as x (x.s.datapoint)}
                    <span class="alm-chip" data-look={x.s.bypassed ? 'bypassed' : x.state.look} title="{x.s.label}: {x.s.bypassed ? t('bypassed') : x.state.text}">
                        <span class="alm-chip-name">{x.s.label}</span><span class="alm-chip-state">{x.s.bypassed ? t('bypassed') : x.state.text}</span>
                    </span>
                {:else}
                    <span class="alm-noted-none"><Icon name="check" size={16} />{t('No alarm')} · {t('All sensors are quiet')}</span>
                {/each}
            </div>
        {/if}
    </div>

    <div class="alm-buttons">
        {#each ['perimeter', 'full'] as level (level)}
            <button
                class="alm-arm"
                data-level={level}
                class:alm-arm-on={armedAt === level}
                aria-pressed={armedAt === level}
                disabled={!operate || busy || (armedAt !== '' && armedAt !== level)}
                title={levelGloss(level, t)}
                onclick={() => onarm(level)}
                data-testid="arm-{level}"
            >
                <Icon name={level} size={22} />
                <span class="alm-arm-label">{levelLabel(level, t)}</span>
                <span class="alm-arm-dot" class:alm-arm-dot-no={blockersOf(area, level).length > 0} aria-hidden="true"></span>
            </button>
        {/each}
        <button class="alm-arm alm-arm-disarm" class:alm-arm-on={area.status === 'DISARMED'} aria-pressed={area.status === 'DISARMED'} disabled={!operate || busy} onclick={ondisarm} data-testid="disarm">
            <Icon name="disarmed" size={22} />
            <span class="alm-arm-label">{t('Disarm')}</span>
        </button>
    </div>

</article>
