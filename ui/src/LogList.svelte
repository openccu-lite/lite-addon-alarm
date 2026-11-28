<script lang="ts">
    // Log entries as a list: when, where, what, who. The dashboard shows the newest, the log's
    // page all of them.
    import {i18n, t} from 'occulite-ui/i18n';

    import {clock, logCategory, logText, sourceLabel, type LogEntry} from './model.js';

    let {entries, now, showArea = true}: {entries: LogEntry[]; now: number; showArea?: boolean} = $props();
</script>

<ol class="alm-log" data-testid="log-list">
    {#each entries as e (e.area + '/' + e.seq)}
        <li class="alm-log-row" data-category={logCategory(e.event)} data-event={e.event}>
            <span class="alm-log-mark" aria-hidden="true"></span>
            <time class="alm-log-time" datetime={e.time}>{clock(e.time, i18n.language, now)}</time>
            <span class="alm-log-text" title={logText(e, t)}>{logText(e, t)}</span>
            <span class="alm-log-meta" title={[showArea ? e.area_name : '', sourceLabel(e.source, t)].filter(Boolean).join(' · ')}>
                {[showArea ? e.area_name : '', sourceLabel(e.source, t)].filter(Boolean).join(' · ')}
            </span>
        </li>
    {:else}
        <li class="alm-log-empty">{t('Nothing has happened yet.')}</li>
    {/each}
</ol>
