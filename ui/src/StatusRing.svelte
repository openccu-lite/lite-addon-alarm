<script lang="ts">
    // The picture of an area's state: a ring in the state's colour with the state's icon in it.
    // While a delay runs the ring empties with it and the seconds stand in the middle; during
    // an alarm a second ring pulses outwards. The box is the same in every state.
    import Icon from './Icon.svelte';
    import type {Tone} from './model.js';

    let {tone, fraction = null, label = ''}: {tone: Tone; fraction?: number | null; label?: string} = $props();
    const R = 44;
    const C = 2 * Math.PI * R;
    const left = $derived(fraction === null ? 1 : Math.max(0, Math.min(1, fraction)));
    const icon = $derived(tone === 'arming' || tone === 'entry' ? '' : tone);
</script>

<div class="alm-ring" data-tone={tone} data-testid="ring">
    {#if tone === 'alarm'}<span class="alm-ring-pulse" aria-hidden="true"></span>{/if}
    <svg viewBox="0 0 100 100" aria-hidden="true">
        <circle class="alm-ring-track" cx="50" cy="50" r={R} />
        <circle class="alm-ring-value" cx="50" cy="50" r={R} stroke-dasharray={C} stroke-dashoffset={C * (1 - left)} transform="rotate(-90 50 50)" data-testid="ring-value" />
    </svg>
    <div class="alm-ring-middle">
        {#if icon}
            {#key icon}<span class="alm-ring-icon"><Icon name={icon} size={38} /></span>{/key}
        {:else}
            <span class="alm-ring-count" data-testid="countdown">{label}</span>
        {/if}
    </div>
</div>
