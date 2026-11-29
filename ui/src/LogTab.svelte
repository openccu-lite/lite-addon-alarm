<script lang="ts">
    // The alarm log: every area's entries, the newest first, by area and by what they are
    // about; and as a CSV file.
    import {DataTable} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';
    import type {DataTableColumn} from 'occulite-ui/table';

    import AreaSwitch from './AreaSwitch.svelte';
    import HelpLink from './HelpLink.svelte';
    import Icon from './Icon.svelte';
    import {get, message} from './api.js';
    import {clock, filterLog, logCategory, logCsv, logText, sourceLabel, type LogEntry, type Overview} from './model.js';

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

    // The log is homematic-manager's table: the newest first as the entries come, sortable by
    // any column, and a search over all of them. The area's column goes when one area is shown.
    const categoryLabel = (e: LogEntry) => CATEGORIES.find((c) => c.id === logCategory(e.event))?.label ?? '';
    const columns = $derived<DataTableColumn<LogEntry>[]>([
        {key: 'time', label: t('Time'), width: 158, fixed: true, value: (e) => clock(e.time, i18n.language, now), sortValue: (e) => Date.parse(e.time) * 1000 + e.seq},
        {key: 'area', label: t('Area'), width: 130, minWidth: 90, value: (e) => e.area_name, hidden: !(overview.areas.length > 1 && !area)},
        {key: 'text', label: t('Event'), width: 480, minWidth: 190, value: (e) => logText(e, t)},
        {key: 'category', label: t('Kind'), width: 170, fixed: true, value: categoryLabel},
        {key: 'who', label: t('By'), width: 190, minWidth: 100, value: (e) => sourceLabel(e.source, t), emptyLast: true},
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
        <div class="alm-tablebox alm-logbox">
            <DataTable rows={shown} {columns} getId={(e) => e.area + '/' + e.seq} columnFilterRow={false} searchBox searchLabel={t('Search…')} caption={t('Alarm log')}
                emptyText={t('Nothing has happened yet.')} noMatchText={t('No entry matches the search.')} rowClass={(e) => 'alm-logline alm-logline-' + logCategory(e.event) + (e.event === 'alarm' ? ' alm-logline-alarm-raised' : '')} testId="log-list">
                {#snippet cell(e, column)}
                    {#if column.key === 'time'}
                        <span class="alm-logwhen"><span class="alm-log-mark" aria-hidden="true"></span><time class="alm-cut alm-log-time" datetime={e.time}>{clock(e.time, i18n.language, now)}</time></span>
                    {:else if column.key === 'area'}
                        <span class="alm-cut" title={e.area_name}>{e.area_name}</span>
                    {:else if column.key === 'text'}
                        <span class="alm-cut alm-log-text" title={logText(e, t)}>{logText(e, t)}</span>
                    {:else if column.key === 'category'}
                        <span class="alm-cut alm-muted">{categoryLabel(e)}</span>
                    {:else}
                        <span class="alm-cut alm-muted" title={sourceLabel(e.source, t)} data-testid="log-who">{sourceLabel(e.source, t)}</span>
                    {/if}
                {/snippet}
            </DataTable>
        </div>
    {:else}
        <p class="alm-muted">{t('Loading…')}</p>
    {/if}
    <p class="alm-muted">{t('Each area keeps its newest 500 entries.')}</p>
</section>
