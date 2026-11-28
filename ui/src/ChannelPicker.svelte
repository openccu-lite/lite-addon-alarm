<script lang="ts">
    // The picker: the system's channels that can be a sensor or an output, with their names, to
    // search and choose from. A channel that is taken, or that cannot be what is looked for,
    // is shown and says why it cannot be chosen.
    import {t} from 'occulite-ui/i18n';

    import {candidates, type Candidate, type Device} from './model.js';

    let {
        devices,
        error,
        what,
        taken,
        onpick,
    }: {devices: Device[] | null; error: string; what: 'sensor' | 'output'; taken: (c: Candidate) => string; onpick: (c: Candidate) => void} = $props();
    let query = $state('');
    const list = $derived(devices ? candidates(devices, what, query) : []);
    const why = (c: Candidate) => taken(c) || (what === 'output' && c.output && c.output.types.length === 0 ? t('cannot be switched on for a time') : '');
</script>

<div class="alm-picker" data-testid="picker">
    <input class="hmm-input alm-picker-search" type="search" placeholder={t('Search…')} bind:value={query} data-testid="picker-search" />
    {#if error}
        <p class="alm-error" role="alert" data-testid="picker-error">{error}</p>
    {:else if !devices}
        <p class="alm-muted">{t('Loading…')}</p>
    {:else}
        <ul class="alm-picker-list">
            {#each list as c (c.channel)}
                <li>
                    <button class="alm-picker-item" disabled={why(c) !== ''} onclick={() => onpick(c)} data-testid="pick-{c.channel}">
                        <span class="alm-picker-name" title={c.name}>{c.name}</span>
                        <span class="alm-picker-meta" title="{c.device} · {c.channel}">{c.device} · {c.channel}{c.rooms ? ' · ' + c.rooms : ''}</span>
                        <span class="alm-picker-why">{why(c)}</span>
                    </button>
                </li>
            {:else}
                <li class="alm-muted alm-picker-none" data-testid="picker-none">{what === 'sensor' ? t('No channel that looks like a sensor matches.') : t('No channel that can be an output matches.')}</li>
            {/each}
        </ul>
    {/if}
</div>
