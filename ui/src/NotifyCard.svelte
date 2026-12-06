<script lang="ts">
    // Messages to a phone, by email, to a chat: not the alarm system's own, but the addon
    // Notify's, which reads the areas' datapoints like any device's. This card says whether it is
    // installed and offers the rules that make messages of an area's alarm and state: one click
    // opens Notify's rule form with the rule filled in, and only the channels are left to choose.
    import {untrack} from 'svelte';
    import {t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import {areaDevice, handOver, NOTIFY_MIN, NOTIFY_NAV, NOTIFY_PAGE, notifyLink, notifyQuery, notifyRules, notifySupports, type NotifyRule, type Overview} from './model.js';

    let {overview}: {overview: Overview} = $props();
    const rules = $derived(notifyRules(t));

    // the area the buttons are for: the first, until another is chosen (and while it exists)
    let chosen = $state('');
    const area = $derived(overview.areas.find((a) => a.key === chosen) ?? overview.areas[0]);

    // the installed Notify's version: a rule made ready by a link needs NOTIFY_MIN. Asked once
    // when the card shows; no answer leaves the buttons as they are.
    let version = $state<string | undefined>();
    $effect(() => {
        if (!overview.notify) return;
        untrack(() => {
            void fetch(`${NOTIFY_PAGE}api/v1/health`, {headers: {Accept: 'application/json'}, credentials: 'same-origin', cache: 'no-store'})
                .then((r) => (r.ok ? r.json() : undefined))
                .then((h: {version?: string} | undefined) => (version = typeof h?.version === 'string' ? h.version : undefined))
                .catch(() => (version = undefined));
        });
    });
    const tooOld = $derived(notifySupports(version) === false);

    function setUp(e: MouseEvent, rule: NotifyRule) {
        if (!area) return;
        // inside the system's shell the rule is handed over and the shell shows Notify; on the
        // page by itself the link does it
        if (handOver(notifyQuery(rule, area))) e.preventDefault();
    }

    function delivery(r: NotifyRule): string {
        const parts = [r.priority === 'high' ? t('priority high') : t('priority normal')];
        if (r.resolved) parts.push(t('also says when it is over'));
        if (r.urgent) parts.push(t('during the quiet hours too'));
        return parts.join(' · ');
    }
</script>

<section class="alm-section alm-notify" data-testid="notify">
    <div class="alm-section-head">
        <h2>{t('Notifications')}</h2>
        <HelpLink topic="notifications" />
    </div>
    {#if overview.notify}
        <p class="alm-muted" data-testid="notify-installed">
            {t('The addon Notify is installed: it sends messages by Pushover, Telegram, email and more. Each button opens a ready-made rule in Notify; there you only choose the channels it sends to and save.')}
            <a href={NOTIFY_NAV} target="_top" data-testid="notify-open">{t('Open Notify')}</a>
        </p>
        {#if tooOld}
            <p class="alm-notify-old" role="status" data-testid="notify-old">
                {t('Notify {version} is installed. The buttons need Notify {min} or later: update it on the system\'s Addons page.', {version: version ?? '', min: NOTIFY_MIN})}
            </p>
        {/if}
        {#if area}
            {#if overview.areas.length > 1}
                <label class="alm-notify-area">
                    <span>{t('Rules for the area')}</span>
                    <select class="hmm-select" value={area.key} onchange={(e) => (chosen = e.currentTarget.value)} data-testid="notify-area">
                        {#each overview.areas as a (a.key)}<option value={a.key}>{a.name}</option>{/each}
                    </select>
                </label>
            {/if}
            <ul class="alm-notify-rules" data-testid="notify-rules">
                {#each rules as r (r.id)}
                    <li data-testid="notify-rule-{r.id}">
                        <div class="alm-notify-what">
                            <span>{r.what}</span>
                            <span class="alm-muted alm-notify-how"><code class="alm-code">{areaDevice(area.key)}</code> <code class="alm-code">{r.datapoint}</code> {r.condition} · {delivery(r)}</span>
                        </div>
                        {#if tooOld}
                            <button class="hmm-button alm-notify-setup" disabled data-testid="notify-setup-{r.id}">{t('Set up in Notify')}</button>
                        {:else}
                            <a class="hmm-button alm-notify-setup" href={notifyLink(r, area)} onclick={(e) => setUp(e, r)} data-testid="notify-setup-{r.id}">{t('Set up in Notify')}</a>
                        {/if}
                    </li>
                {/each}
            </ul>
        {:else}
            <p class="alm-muted" data-testid="notify-no-area">{t('Once there is an area, its rules for Notify are offered here.')}</p>
        {/if}
        <p class="alm-muted">{t('A sensor that cannot be reached and a low battery are service messages of the devices: Notify has its own rule for those.')}</p>
    {:else}
        <p class="alm-muted" data-testid="notify-missing">
            {t('The alarm system sends no messages itself. With the addon Notify from the system\'s addon catalogue an alarm reaches your phone - by Pushover, Telegram, email and more: an area is a device there, and a rule on its datapoints makes the message. Once Notify is installed this page offers the rules ready-made.')}
        </p>
    {/if}
</section>
