<script lang="ts">
    // A yes/no question in the kit's dialog (never window.confirm).
    import type {Snippet} from 'svelte';
    import {Dialog} from 'occulite-ui';
    import {t} from 'occulite-ui/i18n';

    let {
        open,
        title,
        message = '',
        confirmLabel,
        danger = false,
        testId = 'confirm',
        onconfirm,
        onclose,
        children,
    }: {open: boolean; title: string; message?: string; confirmLabel: string; danger?: boolean; testId?: string; onconfirm: () => void; onclose: () => void; children?: Snippet} = $props();
</script>

<Dialog {open} {title} width="min(28rem, calc(100vw - 24px))" minWidth={260} movable={false} {onclose} {testId}>
    {#if message}<p class="alm-dialog-text">{message}</p>{/if}
    {@render children?.()}
    {#snippet buttons()}
        <button class="hmm-button" onclick={onclose} data-testid="{testId}-no">{t('Cancel')}</button>
        <button class={'hmm-button ' + (danger ? 'alm-danger' : 'alm-primary')} onclick={onconfirm} data-testid="{testId}-yes">{confirmLabel}</button>
    {/snippet}
</Dialog>
