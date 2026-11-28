<script lang="ts">
    // The alarm log: every area's entries, the newest first, by area and by what they are
    // about; and as a CSV file.
    import {t} from 'occulite-ui/i18n';

    import AreaSwitch from './AreaSwitch.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import LogList from './LogList.svelte';
    import {get, message} from './api.js';
    import {filterLog, logCsv, type LogEntry, type Overview} from './model.js';

    let {overview, now, area = $bindable()}: {overview: Overview; now: number; area: string} = $props();

    let entries = $state<LogEntry[]>([]);
    let error = $state('');
    let loaded = $state(false);
    let category = $state('');
    const shown = $derived(filterLog(entries, category));

    // read again whenever the newest entry the overview knows is another one, or the area is
    const newest = $derived(overview.log[0] ? overview.log[0].area + '/' + overview.log[0].seq : '');
    $effect(() => {
        void newest;
        const of = area;
        get<{entries: LogEntry[]}>(`api/v1/log${of ? '?area=' + encodeURIComponent(of) : ''}`).then(
            (out) => {
                if (of !== area) return;
                entries = out.entries;
                error = '';
                loaded = true;
            },
            (e) => {
                error = message(e);
                loaded = true;
            },
        );
    });

    const CATEGORIES = $derived([
        {id: '', label: t('Everything')},
        {id: 'alarm', label: t('Alarms')},
        {id: 'arming', label: t('Arming and disarming')},
        {id: 'trouble', label: t('Trouble')},
        {id: 'settings', label: t('Settings and tests')},
    ]);

    const csvHref = $derived('data:text/csv;charset=utf-8,' + encodeURIComponent('﻿' + logCsv(shown, t)));
</script>

<section class="alm-section" data-testid="log">
    <div class="alm-section-head">
        <h2>{t('Alarm log')}</h2>
        <HelpLink topic="log" />
        <span class="alm-spacer"></span>
        <a class="hmm-button alm-iconbutton" href={csvHref} download="alarm-log.csv" data-testid="log-csv"><Icon name="download" />CSV</a>
    </div>
    <div class="alm-filters">
        {#if overview.areas.length > 1}<AreaSwitch areas={overview.areas} active={area} all onselect={(k) => (area = k)} />{/if}
        <label class="alm-filter">
            <span class="alm-label">{t('Show')}</span>
            <select class="hmm-select" bind:value={category} data-testid="log-category">
                {#each CATEGORIES as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
            </select>
        </label>
        <span class="alm-muted" data-testid="log-count">{t('{n} entries', {n: shown.length}, shown.length)}</span>
    </div>
    {#if error}<p class="alm-error" role="alert">{error}</p>{/if}
    {#if loaded}
        <div class="alm-panel alm-logpage"><LogList entries={shown} {now} showArea={overview.areas.length > 1 && !area} /></div>
    {:else}
        <p class="alm-muted">{t('Loading…')}</p>
    {/if}
    <p class="alm-muted">{t('Each area keeps its newest 500 entries.')}</p>
</section>
