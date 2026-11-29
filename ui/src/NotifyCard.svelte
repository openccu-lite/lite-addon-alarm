<script lang="ts">
    // Messages to a phone, by email, to a chat: not the alarm system's own, but the addon
    // Notify's, which reads the areas' datapoints like any device's. This card says whether it is
    // installed and which rules make messages of an area's alarm and state.
    import {t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import {areaDevice, notifyRules, type Overview} from './model.js';

    let {overview}: {overview: Overview} = $props();
    const rules = $derived(notifyRules(t));
</script>

<section class="alm-section alm-notify" data-testid="notify">
    <div class="alm-section-head">
        <h2>{t('Notifications')}</h2>
        <HelpLink topic="notifications" />
    </div>
    {#if overview.notify}
        <p class="alm-muted" data-testid="notify-installed">
            {t('The addon Notify is installed: it sends messages by Pushover, Telegram, email and more. An area is a device of the interface "Alarm" there; a datapoint rule in Notify makes a message of it.')}
            <a href="/nav/notify" target="_top" data-testid="notify-open">{t('Open Notify')}</a>
        </p>
        {#if overview.areas.length > 0}
            <p class="alm-muted">
                {t('The devices:')}
                {#each overview.areas as a, i (a.key)}{i > 0 ? ', ' : ' '}<span class="alm-notify-device">{a.name} <code class="alm-code" data-testid="notify-device-{a.key}">{areaDevice(a.key)}</code></span>{/each}
            </p>
        {/if}
        <table class="alm-notify-rules" data-testid="notify-rules">
            <thead>
                <tr><th>{t('A message for')}</th><th>{t('Datapoint')}</th><th>{t('Condition')}</th><th>{t('Priority')}</th><th>{t('Also when it is over')}</th></tr>
            </thead>
            <tbody>
                {#each rules as r (r.id)}
                    <tr data-testid="notify-rule-{r.id}">
                        <td>{r.what}</td>
                        <td><code class="alm-code">{r.datapoint}</code></td>
                        <td>{r.condition}</td>
                        <td>{r.priority === 'high' ? t('high') : t('normal')}</td>
                        <td>{r.resolved ? t('yes') : t('no')}</td>
                    </tr>
                {/each}
            </tbody>
        </table>
        <p class="alm-muted">{t('A sensor that cannot be reached and a low battery are service messages of the devices: Notify has its own rule for those.')}</p>
    {:else}
        <p class="alm-muted" data-testid="notify-missing">
            {t('The alarm system sends no messages itself. With the addon Notify from the system\'s addon catalogue an alarm reaches your phone - by Pushover, Telegram, email and more: an area is a device there, and a rule on its datapoints makes the message. Once Notify is installed this page shows the rules.')}
        </p>
    {/if}
</section>
