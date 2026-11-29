<script lang="ts">
    // The page's own pictures (icons.ts), drawn in the colour of the text.
    import {PATHS} from './icons.js';

    let {name, size = 16}: {name: string; size?: number} = $props();
</script>

<svg class="alm-icon" viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    {#each PATHS[name] ?? [] as d (d)}<path {d} />{/each}
</svg>
