<script lang="ts">
    // Which area a tab shows: one button per area, each with its state's colour.
    import {t} from 'occulite-ui/i18n';

    import {statusLabel, toneOf, type Area} from './model.js';

    let {areas, active, all = false, onselect}: {areas: Area[]; active: string; all?: boolean; onselect: (key: string) => void} = $props();
</script>

<div class="alm-switch" role="tablist" aria-label={t('Area')} data-testid="area-switch">
    {#if all}
        <button role="tab" class="alm-switch-item" class:alm-switch-on={active === ''} aria-selected={active === ''} onclick={() => onselect('')} data-testid="area-all">{t('All areas')}</button>
    {/if}
    {#each areas as a (a.key)}
        <button role="tab" class="alm-switch-item" class:alm-switch-on={active === a.key} aria-selected={active === a.key} title="{a.name}: {statusLabel(a.status, t)}" onclick={() => onselect(a.key)} data-testid="area-pick-{a.key}">
            <span class="alm-switch-dot" data-tone={toneOf(a.status)} aria-hidden="true"></span><span class="alm-switch-name">{a.name}</span>
        </button>
    {/each}
</div>
