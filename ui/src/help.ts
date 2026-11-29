// Where the guide is: the daemon serves docs/de/handbuch.md and docs/en/guide.md as pages at
// docs/de/ and docs/en/ below the page's own path.

/** The anchors of the guide the page links; the guide has each in both languages (a Go test). */
export const TOPICS = [
    'overview',
    'howto',
    'not',
    'dashboard',
    'states',
    'arming',
    'arm-anyway',
    'alarm',
    'alarm-memory',
    'warnings',
    'rights',
    'areas',
    'area-times',
    'area-switches',
    'sensors',
    'sensor-kinds',
    'sensor-switches',
    'walk-test',
    'outputs',
    'output-test',
    'player',
    'prealarm',
    'webhooks',
    'controls',
    'keypad',
    'log',
    'interface',
    'programs',
    'notifications',
    'from-ccu',
] as const;
export type Topic = (typeof TOPICS)[number];

export function docUrl(language: string, topic: string): string {
    const lang = language === 'de' ? 'de' : 'en';
    return `docs/${lang}/#${topic}`;
}
