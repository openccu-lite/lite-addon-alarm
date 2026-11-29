import {defineConfig, devices} from '@playwright/test';

// The page against the daemon and the fake system (scripts/dev-serve.sh): build the page first
// (npm run build). Run as `env -u WAYLAND_DISPLAY -u DISPLAY npx playwright test` on WSL.
// Four projects: desktop and phone width, each light and dark. The specs share the one house
// and put it right before each test, so they run one after the other.
const phone = {viewport: {width: 390, height: 844}, isMobile: true, hasTouch: true};
export default defineConfig({
    testDir: 'e2e',
    timeout: 45_000,
    expect: {timeout: 10_000},
    workers: 1,
    reporter: 'list',
    use: {baseURL: 'http://127.0.0.1:18311/addons/alarm/', locale: 'en-GB'},
    projects: [
        {name: 'desktop-light', use: {...devices['Desktop Chrome'], colorScheme: 'light'}},
        {name: 'desktop-dark', use: {...devices['Desktop Chrome'], colorScheme: 'dark'}},
        {name: 'phone-light', use: {...devices['Desktop Chrome'], ...phone, colorScheme: 'light'}},
        {name: 'phone-dark', use: {...devices['Desktop Chrome'], ...phone, colorScheme: 'dark'}},
    ],
    webServer: [
        {
            command: '../scripts/dev-serve.sh',
            env: {ALARM_SEED: 'ui/e2e/seed', TZ: 'Europe/Berlin'},
            url: 'http://127.0.0.1:18311/addons/alarm/api/v1/health',
            reuseExistingServer: false,
            timeout: 120_000,
        },
        // a second one without any area: the empty dashboard, the first area - and with the addon
        // that sends messages "installed"
        {
            command: '../scripts/dev-serve.sh',
            env: {ALARM_PORT: '18312', ALARM_SYSTEM_PORT: '18092', ALARM_NOTIFY: '1', TZ: 'Europe/Berlin'},
            url: 'http://127.0.0.1:18312/addons/alarm/api/v1/health',
            reuseExistingServer: false,
            timeout: 120_000,
        },
    ],
});
