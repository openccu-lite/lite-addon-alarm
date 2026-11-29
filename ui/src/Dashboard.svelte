<script lang="ts">
    // The start page: every area as a panel, what is not in order, and the newest log entries.
    import {t} from 'occulite-ui/i18n';

    import AreaCard from './AreaCard.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import LogList from './LogList.svelte';
    import {warnings, type Overview, type WarningKind} from './model.js';

    let {
        overview,
        now,
        busy,
        onarm,
        ondisarm,
        onsilence,
        onacknowledge,
    }: {
        overview: Overview;
        now: number;
        busy: string;
        onarm: (key: string, level: string) => void;
        ondisarm: (key: string) => void;
        onsilence: (key: string) => void;
        onacknowledge: (key: string) => void;
    } = $props();

    const operate = $derived(overview.rights !== 'read');
    const list = $derived(warnings(overview, t));
    const ICONS: Record<WarningKind, string> = {state: 'state', interface: 'signal', output: 'siren', tamper: 'warning', unreachable: 'signal', battery: 'battery', unknown: 'eye', file: 'file'};
</script>

<div class="alm-dash" data-testid="dashboard">
    {#if !operate}
        <div class="alm-readonly" role="note" data-testid="read-only">
            <Icon name="eye" size={16} /><span>{t('View only: this login may not arm or disarm.')}</span><HelpLink topic="rights" />
        </div>
    {/if}
    {#if overview.areas.length === 0}
        <section class="alm-empty" data-testid="no-areas">
            <div class="alm-empty-icon"><Icon name="full" size={56} /></div>
            <h2>{t('No area is set up yet')}</h2>
            <p>{t('An area is a part of the house that is armed and disarmed as one: its sensors, its sirens and lights, its delays.')}</p>
            <p class="alm-empty-howto">{t('New to it? The first steps: an area, its sensors, a message as the alarm.')} <HelpLink topic="howto" /></p>
            {#if overview.rights === 'admin'}
                <a class="hmm-button alm-primary alm-empty-button" href="#/areas" data-testid="setup">{t('Set up an area')}</a>
            {/if}
        </section>
    {:else}
        <div class="alm-tiles">
            {#each overview.areas as area (area.key)}
                <AreaCard {area} {now} {operate} busy={busy === area.key} onarm={(level) => onarm(area.key, level)} ondisarm={() => ondisarm(area.key)} onsilence={() => onsilence(area.key)} onacknowledge={() => onacknowledge(area.key)} />
            {/each}
            <section class="alm-panel" data-testid="warnings" aria-label={t('Warnings')}>
                <header class="alm-panel-head">
                    <h2>{t('Warnings')}</h2>
                    <span class="alm-badge" class:alm-badge-none={list.length === 0} data-testid="warning-count">{list.length}</span>
                    <HelpLink topic="warnings" />
                </header>
                <ul class="alm-warnings">
                    {#each list as w (w.kind + w.area + w.text)}
                        <li class="alm-warning" data-kind={w.kind}>
                            <span class="alm-warning-icon"><Icon name={ICONS[w.kind]} size={16} /></span>
                            <span class="alm-warning-text" title={w.text}>{w.text}</span>
                            <span class="alm-warning-area" title={w.area}>{w.area}</span>
                        </li>
                    {:else}
                        <li class="alm-warning-none"><Icon name="check" size={16} />{t('Everything is in order.')}</li>
                    {/each}
                </ul>
            </section>
            <section class="alm-panel alm-panel-wide" data-testid="latest" aria-label={t('Latest events')}>
                <header class="alm-panel-head">
                    <h2>{t('Latest events')}</h2>
                    <a class="alm-panel-link" href="#/log" data-testid="to-log">{t('Alarm log')}</a>
                </header>
                <LogList entries={overview.log.slice(0, 8)} {now} showArea={overview.areas.length > 1} />
            </section>
        </div>
    {/if}
</div>
