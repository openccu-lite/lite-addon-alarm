// What the page knows about the alarm system: the forms of the API's answers, and everything
// that is reckoned from them - what a state looks like, how much of a delay is left, what keeps
// an area from arming, which warnings there are, what a log entry says. The components only
// draw what this module answers; its tests hold it.

/** Translates a text of messages.ts (the kit's `t`). */
export type T = (key: string, params?: Record<string, string | number>, count?: number) => string;

export type Status = 'DISARMED' | 'ARMING' | 'ARMED_PERIMETER' | 'ARMED_FULL' | 'ENTRY_DELAY' | 'TRIGGERED';
export type Level = 'perimeter' | 'full';
export type Rights = 'read' | 'operate' | 'admin';

export const LEVELS: readonly Level[] = ['perimeter', 'full'];
export const SENSOR_KINDS = ['door', 'window', 'motion', 'tamper', 'hazard', 'panic', 'outdoor'] as const;
export const ALARM_KINDS = ['intrusion', 'tamper', 'panic', 'hazard'] as const;
export const OUTPUT_TYPES = ['siren', 'light', 'switch', 'player'] as const;
export const CONTROL_ACTIONS = ['arm_full', 'arm_perimeter', 'disarm', 'panic'] as const;

export interface SensorConfig {
    datapoint: string;
    name: string;
    kind: string;
    levels: string[];
    entry_delay: boolean;
    always: boolean;
    may_be_open: boolean;
    silent: boolean;
    active: (string | number | boolean)[];
    /** A webhook sensor's secret: the last part of the address a camera calls. Only an administrator is told it. */
    token?: string;
    /** The addresses and ranges a webhook sensor may be called from; empty: from anywhere. */
    allow?: string[];
}

export interface OutputConfig {
    channel: string;
    name: string;
    type: string;
    on: string[];
    not_when_silent: boolean;
    confirm: boolean;
    /** On at a pre-alarm too. */
    prealarm: boolean;
    values: Record<string, string | number | boolean>;
}

/** An area's pre-alarm: how long its outputs are on, the pause after it, and when it becomes an alarm. Seconds. */
export interface PrealarmConfig {
    duration: number;
    cooldown: number;
    escalate: boolean;
    window: number;
    sustain: number;
}

/** A control device: a key of a remote or a wall button, or a keypad's code - a press, and what it does. */
export interface ControlConfig {
    datapoint: string;
    name: string;
    action: string;
}

/** An area's file; its times are whole seconds. */
export interface AreaConfig {
    key: string;
    name: string;
    exit_delay: {perimeter: number; full: number};
    entry_delay: number;
    alarm_duration: number;
    light_duration: number;
    alarms_per_arming: number;
    silent: boolean;
    unreachable_is_alarm: boolean;
    rpc_may_arm: boolean;
    controls_may_bypass: boolean;
    prealarm: PrealarmConfig;
    sensors: SensorConfig[];
    outputs: OutputConfig[];
    controls: ControlConfig[];
}

export interface Blocker {
    datapoint: string;
    label: string;
    reason: string;
}

export interface Activation {
    kind: string;
    sensor: string;
    datapoint?: string;
    at: string;
    silent?: boolean;
}

export interface Memory {
    first: Activation;
    more: Activation[];
    dropped: number;
}

export interface SensorView {
    datapoint: string;
    label: string;
    system_name?: string;
    kind: string;
    known: boolean;
    active: boolean;
    last_active?: string;
    tamper: boolean;
    unreachable: boolean;
    low_battery: boolean;
    bypassed: boolean;
    waiting: boolean;
}

export interface OutputView {
    channel: string;
    label: string;
    system_name?: string;
    type: string;
    acoustic: boolean;
    optical: boolean;
    testing: boolean;
    failed?: string;
    unreachable: boolean;
    low_battery: boolean;
}

export interface ControlView {
    datapoint: string;
    label: string;
    system_name?: string;
    action: string;
    last_press?: string;
    tamper: boolean;
    unreachable: boolean;
    low_battery: boolean;
}

export interface Area {
    key: string;
    name: string;
    status: Status;
    level: string;
    deadline?: string;
    delay: number;
    blockers: Record<string, Blocker[]>;
    alarm: Memory | null;
    sounding: boolean;
    lit: boolean;
    silenced: boolean;
    alarm_until?: string;
    light_until?: string;
    /** The pre-alarm that runs, or ran last since the arming. */
    prealarm?: PrealarmView | null;
    sensors: SensorView[];
    outputs: OutputView[];
    controls: ControlView[];
    interfaces_down: string[];
    state_lost: boolean;
    unsaved?: string;
    config: AreaConfig;
}

export interface PrealarmView {
    running: boolean;
    sensor: string;
    at: string;
    until?: string;
    quiet?: string;
}

export interface LogEntry {
    area: string;
    area_name: string;
    seq: number;
    time: string;
    event: string;
    status: string;
    source?: string;
    kind?: string;
    sensors?: string[];
    detail?: string;
    /** For a refusal: the same refusal came this many times more since `since`, not written one by one. */
    repeated?: number;
    since?: string;
}

export interface Overview {
    rev: number;
    now: string;
    version: string;
    rights: Rights;
    user: string;
    max_areas: number;
    areas: Area[];
    bad_files: {path: string; error: string}[];
    log: LogEntry[];
    /** The addon that sends messages (lite-addon-notify) is installed on this system. */
    notify?: boolean;
    /** Where the webhook sensors are called on this system; a sensor's token follows it. */
    hook_path?: string;
}

export interface Proposal {
    datapoint: string;
    kind: string;
    levels: string[];
    active: (string | number | boolean)[];
}

export interface OutputChoice {
    types: string[];
    reason?: string;
    tones?: string[];
    lights?: string[];
    level?: boolean;
    /** How many entries an MP3 player's list of sound files has. */
    sounds?: number;
}

/** A control device a channel can be: for a keypad's code its number and what the press does. */
export interface ControlChoice {
    datapoint: string;
    action?: string;
    code?: number;
}

export interface DeviceChannel {
    address: string;
    name?: string;
    type: string;
    rooms?: string[];
    sensors?: Proposal[];
    output?: OutputChoice;
    controls?: ControlChoice[];
}

export interface Device {
    interface: string;
    address: string;
    name?: string;
    type: string;
    channels: DeviceChannel[];
}

export interface Problem {
    sensor?: string;
    output?: string;
    control?: string;
    error: string;
}

// --- the states ---

/** The look of a status: its colour's name (a CSS class and token) and its picture. */
export type Tone = 'disarmed' | 'arming' | 'perimeter' | 'full' | 'entry' | 'alarm';

const TONES: Record<Status, Tone> = {
    DISARMED: 'disarmed',
    ARMING: 'arming',
    ARMED_PERIMETER: 'perimeter',
    ARMED_FULL: 'full',
    ENTRY_DELAY: 'entry',
    TRIGGERED: 'alarm',
};

export function toneOf(status: string): Tone {
    return TONES[status as Status] ?? 'disarmed';
}

/** The one word of a status. */
export function statusLabel(status: string, t: T): string {
    switch (status) {
        case 'ARMING':
            return t('Exit delay');
        case 'ARMED_PERIMETER':
            return t('Perimeter');
        case 'ARMED_FULL':
            return t('Full protection');
        case 'ENTRY_DELAY':
            return t('Entry delay');
        case 'TRIGGERED':
            return t('Alarm');
    }
    return t('Disarmed');
}

export function levelLabel(level: string, t: T): string {
    return level === 'perimeter' ? t('Perimeter') : t('Full protection');
}

/** The gloss of a level: who is where, and what is watched. */
export function levelGloss(level: string, t: T): string {
    return level === 'perimeter' ? t('at home - doors and windows') : t('away - all sensors');
}

/** The line under a status: what it means right now. */
export function statusGloss(area: Area, t: T): string {
    switch (area.status) {
        case 'ARMING':
            return t('{level} in a moment - leave now', {level: levelLabel(area.level, t)});
        case 'ARMED_PERIMETER':
        case 'ARMED_FULL':
            return levelGloss(area.level, t);
        case 'ENTRY_DELAY':
            return t('Disarm now - the alarm follows');
        case 'TRIGGERED':
            return area.silenced ? t('Silenced - the alarm is still noted') : area.level ? levelLabel(area.level, t) : t('Disarmed');
    }
    return t('Hazard and panic sensors only');
}

// --- time ---

/** The seconds left until a deadline, never below 0; 0 without one. now is the daemon's time in ms. */
export function secondsLeft(deadline: string | undefined, now: number): number {
    if (!deadline) return 0;
    const left = (Date.parse(deadline) - now) / 1000;
    return Number.isFinite(left) && left > 0 ? left : 0;
}

/** How much of a delay is left, from 1 (all of it) to 0. */
export function fractionLeft(deadline: string | undefined, delay: number, now: number): number {
    if (!deadline || !(delay > 0)) return 0;
    return Math.min(1, secondsLeft(deadline, now) / delay);
}

/** Seconds as a countdown reads them: 0:24, 2:05. A second that has begun counts. */
export function countdown(seconds: number): string {
    const s = Math.max(0, Math.ceil(seconds));
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** Whether an area counts a delay down. */
export const counting = (area: Area) => area.status === 'ARMING' || area.status === 'ENTRY_DELAY';

/** A time of day, and the date before it when it is not today's. */
export function clock(iso: string | undefined, language: string, now: number): string {
    const d = iso ? new Date(iso) : null;
    if (!d || Number.isNaN(d.getTime())) return '';
    const locale = language === 'de' ? 'de-DE' : 'en-GB';
    const time = d.toLocaleTimeString(locale, {hour: '2-digit', minute: '2-digit', second: '2-digit'});
    const today = new Date(now);
    if (d.getFullYear() === today.getFullYear() && d.getMonth() === today.getMonth() && d.getDate() === today.getDate()) return time;
    return d.toLocaleDateString(locale, {day: '2-digit', month: '2-digit', year: 'numeric'}) + ' ' + time;
}

/** How long ago something was: "12 s", "5 min", "3 h", "2 d". */
export function ago(iso: string | undefined, now: number, t: T): string {
    if (!iso) return '';
    const s = Math.max(0, Math.floor((now - Date.parse(iso)) / 1000));
    if (!Number.isFinite(s)) return '';
    if (s < 60) return t('{n} s ago', {n: s});
    if (s < 3600) return t('{n} min ago', {n: Math.floor(s / 60)});
    if (s < 86400) return t('{n} h ago', {n: Math.floor(s / 3600)});
    return t('{n} d ago', {n: Math.floor(s / 86400)});
}

/** A length of time as a setting reads: "30 s", "3 min", "1 h", "1 min 30 s". */
export function span(seconds: number, t: T): string {
    const parts: string[] = [];
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    const s = seconds % 60;
    if (h) parts.push(t('{n} h', {n: h}));
    if (m) parts.push(t('{n} min', {n: m}));
    if (s || parts.length === 0) parts.push(t('{n} s', {n: s}));
    return parts.join(' ');
}

// --- readiness ---

export function reasonLabel(reason: string, t: T): string {
    switch (reason) {
        case 'open':
            return t('open');
        case 'unknown':
            return t('no value yet');
        case 'tamper':
            return t('tamper');
        case 'unreachable':
            return t('unreachable');
        case 'interface':
            return t('interface down');
    }
    return reason;
}

/** The sensors that keep an area from arming at a level. */
export function blockersOf(area: Area, level: string): Blocker[] {
    return area.blockers[level] ?? [];
}

/** "Fenster Küche (open), Bewegung Flur (unreachable)". */
export function blockerText(list: Blocker[], t: T): string {
    return list.map((b) => `${b.label} (${reasonLabel(b.reason, t)})`).join(', ');
}

function notReady(list: Blocker[], t: T): string {
    const open = list.every((b) => b.reason === 'open');
    return open ? t('{n} sensors open', {n: list.length}, list.length) : t('{n} sensors not in order', {n: list.length}, list.length);
}

/** The readiness of an area: whether it can be armed, the line that says so, and the line's tooltip. */
export interface Readiness {
    ready: boolean;
    text: string;
    title: string;
}

export function readiness(area: Area, t: T): Readiness {
    if (area.status !== 'DISARMED' && !(area.status === 'TRIGGERED' && !area.level)) {
        // armed: what is left out says more than what would block
        const left = area.sensors.filter((s) => s.bypassed).map((s) => s.label);
        const waiting = area.sensors.filter((s) => s.waiting).map((s) => s.label);
        const parts: string[] = [];
        if (left.length) parts.push(t('Bypassed: {names}', {names: left.join(', ')}));
        if (waiting.length) parts.push(t('Not watched yet: {names}', {names: waiting.join(', ')}));
        const text = parts.join(' · ') || t('All sensors are watched');
        return {ready: parts.length === 0, text, title: text};
    }
    const p = blockersOf(area, 'perimeter');
    const f = blockersOf(area, 'full');
    if (p.length === 0 && f.length === 0) return {ready: true, text: t('Ready'), title: t('Ready')};
    const names = (list: Blocker[]) => blockerText(list, t);
    if (p.length === 0) {
        return {ready: false, text: t('Full protection not ready: {what}', {what: notReady(f, t)}), title: names(f)};
    }
    // what blocks the perimeter blocks full protection too; the longer list is the one to show
    const list = f.length >= p.length ? f : p;
    return {ready: false, text: t('Not ready: {what}', {what: notReady(list, t)}), title: names(list)};
}

/** Whether two lists name the same sensors. */
export function sameBlockers(a: Blocker[], b: Blocker[]): boolean {
    const key = (list: Blocker[]) =>
        list
            .map((x) => x.datapoint)
            .sort()
            .join('\n');
    return key(a) === key(b);
}

// --- the alarm ---

export function alarmKindLabel(kind: string, t: T): string {
    switch (kind) {
        case 'intrusion':
            return t('Intrusion');
        case 'tamper':
            return t('Tamper');
        case 'panic':
            return t('Panic');
        case 'hazard':
            return t('Hazard');
    }
    return kind;
}

/** A sensor's name as an alarm shows it: the panic command has none of its own. */
export function activationName(a: Activation, t: T): string {
    return a.sensor.startsWith('panic (') ? t('Panic, from the page or over the interface') : a.sensor;
}

/** How many sensors raised the alarm after the first. */
export const furtherActivations = (m: Memory) => m.more.length + m.dropped;

/**
 * Whether an alarm's outputs can be silenced right now: an output sounds or is lit. An area
 * without outputs, or whose light duration runs on with nothing lit, has "Acknowledge" alone.
 */
export const canSilence = (area: Area) => (area.sounding || area.lit) && !area.silenced && area.outputs.some((o) => o.acoustic || o.optical);

/** Whether an area's alarm is running (it shows as an alarm, not as a memory). */
export const alarmRuns = (area: Area) => area.status === 'TRIGGERED' || area.sounding || area.lit;

// --- sensors ---

export function sensorKindLabel(kind: string, t: T): string {
    switch (kind) {
        case 'door':
            return t('Door');
        case 'window':
            return t('Window');
        case 'motion':
            return t('Motion');
        case 'tamper':
            return t('Tamper');
        case 'hazard':
            return t('Hazard (smoke, water)');
        case 'panic':
            return t('Panic');
        case 'outdoor':
            return t('Outdoor (pre-alarm)');
    }
    return kind;
}

/** A sensor's state as one word, and how it looks: quiet, active, trouble or unknown. */
export interface SensorState {
    text: string;
    look: 'quiet' | 'active' | 'trouble' | 'unknown';
}

export function sensorState(s: SensorView, t: T): SensorState {
    if (s.tamper) return {text: t('tamper'), look: 'trouble'};
    if (s.unreachable) return {text: t('unreachable'), look: 'trouble'};
    if (!s.known) return {text: t('no value yet'), look: 'unknown'};
    if (s.active) {
        switch (s.kind) {
            case 'door':
            case 'window':
                return {text: t('open'), look: 'active'};
            case 'motion':
            case 'outdoor':
                return {text: t('motion'), look: 'active'};
        }
        return {text: t('active'), look: 'active'};
    }
    switch (s.kind) {
        case 'door':
        case 'window':
            return {text: t('closed'), look: 'quiet'};
    }
    return {text: t('quiet'), look: 'quiet'};
}

/** A sensor's switches as the list names them: entry delay, always active, may be open, silent. */
export function sensorOptions(cfg: SensorConfig | undefined, t: T): string[] {
    if (!cfg) return [];
    return [cfg.entry_delay && t('entry delay'), cfg.always && t('always active'), cfg.may_be_open && t('may be open'), cfg.silent && t('silent')].filter((x): x is string => !!x);
}

/** An output's switches as the list names them. */
export function outputOptions(cfg: OutputConfig | undefined, t: T): string[] {
    if (!cfg) return [];
    return [cfg.prealarm && t('at a pre-alarm'), cfg.confirm && t('confirmation tones'), cfg.not_when_silent && t('not at a silent alarm')].filter((x): x is string => !!x);
}

/** Whether a sensor of a kind is watched in every state without the file saying so. */
export const alwaysKind = (kind: string) => kind === 'hazard' || kind === 'panic';

/** Whether a sensor of a kind has no levels: always active, or outdoors (counted while armed at full protection). */
export const levelless = (kind: string) => alwaysKind(kind) || kind === 'outdoor';

/** The levels a new sensor of a kind is watched at. */
export function defaultLevels(kind: string): string[] {
    if (levelless(kind)) return [];
    return kind === 'motion' ? ['full'] : ['perimeter', 'full'];
}

/** Puts a sensor's settings right for its kind: what the kind cannot have is taken away. */
export function fitSensor(s: SensorConfig): SensorConfig {
    const out = {...s, levels: [...s.levels], active: [...s.active]};
    if (alwaysKind(out.kind)) out.always = false;
    const always = out.always || alwaysKind(out.kind);
    if (always) {
        out.levels = [];
        out.entry_delay = false;
        out.may_be_open = false;
    }
    if (out.kind === 'tamper') {
        out.entry_delay = false;
        out.may_be_open = false;
    }
    if (out.kind !== 'panic') out.silent = false;
    if (out.kind === 'outdoor') {
        out.levels = [];
        out.always = false;
        out.entry_delay = false;
        out.may_be_open = false;
    }
    if (isWebhook(out.datapoint)) {
        out.kind = 'outdoor';
        out.active = [];
    } else {
        delete out.token;
        delete out.allow;
    }
    return out;
}

// --- webhook sensors ---

/** The interface of the webhook sensors: an address a camera calls, not a device's datapoint. */
export const WEBHOOK = 'Webhook';

export const isWebhook = (datapoint: string) => datapoint.startsWith(WEBHOOK + '/');

const TOKEN_CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';

/** A new random token: 40 characters a camera can put in an address. */
export function newToken(random: (a: Uint8Array) => Uint8Array = (a) => crypto.getRandomValues(a)): string {
    // (64 characters: a byte's six lower bits pick one, each equally often)
    return Array.from(random(new Uint8Array(40)), (b) => TOKEN_CHARS[b & 63]).join('');
}

/** A webhook sensor's id from its name: "Kamera Einfahrt" becomes "kamera-einfahrt", unique among the taken ones. */
export function webhookId(name: string, taken: string[]): string {
    const base =
        name
            .toLowerCase()
            .replace(/ä/g, 'ae')
            .replace(/ö/g, 'oe')
            .replace(/ü/g, 'ue')
            .replace(/ß/g, 'ss')
            .replace(/[^a-z0-9]+/g, '-')
            .replace(/^-+|-+$/g, '')
            .slice(0, 40) || 'kamera';
    let id = base;
    for (let n = 2; taken.includes(id); n++) id = `${base}-${n}`;
    return id;
}

/** A new webhook sensor for a camera: an outdoor sensor with its own token. */
export function webhookSensor(name: string, taken: string[], token: string): SensorConfig {
    const id = webhookId(name, taken.filter(isWebhook).map((d) => d.split('/')[1]!.replace(/:1$/, '')));
    return {datapoint: `${WEBHOOK}/${id}:1/MOTION`, name, kind: 'outdoor', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: [], token, allow: []};
}

/** The address a camera calls: the system's address, the path, the token. */
export function hookUrl(origin: string, path: string | undefined, token: string | undefined): string {
    return path && token ? origin + path + token : '';
}

/** A webhook sensor's list of addresses as a field writes it: one per line or separated by commas. */
export function parseAllow(text: string): string[] {
    return text
        .split(/[\s,]+/)
        .map((x) => x.trim())
        .filter((x) => x !== '');
}

/** Whether an entry of the list looks like an address or a range (the system checks it again). */
export function allowEntryOk(entry: string): boolean {
    const v4 = /^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}(\/(3[0-2]|[12]?\d))?$/;
    const v6 = /^[0-9a-fA-F:]*:[0-9a-fA-F:.]*(\/(12[0-8]|1[01]\d|[1-9]?\d))?$/;
    return v4.test(entry) || v6.test(entry);
}

/** A sensor from what the picker proposes for a channel. */
export function sensorFromProposal(channel: string, name: string, p: Proposal): SensorConfig {
    return fitSensor({
        datapoint: `${channel}/${p.datapoint}`,
        name,
        kind: p.kind,
        levels: [...p.levels],
        entry_delay: false,
        always: false,
        may_be_open: false,
        silent: false,
        active: [...p.active],
    });
}

/** A sensor for a datapoint typed by hand: a key's press is a panic key, anything else a window to begin with. */
export function sensorByHand(datapoint: string): SensorConfig {
    const kind = /\/PRESS_(SHORT|LONG)$/.test(datapoint) ? 'panic' : 'window';
    return fitSensor({datapoint, name: '', kind, levels: defaultLevels(kind), entry_delay: false, always: false, may_be_open: false, silent: false, active: []});
}

/** The values a sensor names as active, as a field shows them: "OPEN, 2". */
export function activeText(values: (string | number | boolean)[]): string {
    return values.map(String).join(', ');
}

/** The values of such a field: numbers and true/false as what they are, the rest as text. */
export function parseActive(text: string): (string | number | boolean)[] {
    const out: (string | number | boolean)[] = [];
    for (const raw of text.split(',')) {
        const v = raw.trim();
        if (!v) continue;
        if (v === 'true' || v === 'false') out.push(v === 'true');
        else if (/^-?\d+(\.\d+)?$/.test(v)) out.push(Number(v));
        else out.push(v);
    }
    return out;
}

/** One channel the picker offers, with its device. */
export interface Candidate {
    /** "Interface/ADDRESS:CH". */
    channel: string;
    /** The channel's name, or its device's. */
    name: string;
    device: string;
    type: string;
    rooms: string;
    sensors: Proposal[];
    output: OutputChoice | null;
}

/** Whether a device is one of the system's virtual remotes (HmIP-RCV-50, HM-RCV-50): fifty keys that are no device in a room. */
export const virtualRemote = (d: Device) => /^(HmIP|HM)-RCV-/.test(d.type);

/**
 * The channels of the system's devices that can be a sensor ('sensor') or an output ('output'),
 * those a search names; the keys of the virtual remotes after the real devices.
 */
export function candidates(devices: Device[], what: 'sensor' | 'output', query: string): Candidate[] {
    const q = query.trim().toLowerCase();
    const out: Candidate[] = [];
    for (const d of [...devices.filter((d) => !virtualRemote(d)), ...devices.filter(virtualRemote)]) {
        for (const c of d.channels) {
            const fits = what === 'sensor' ? (c.sensors?.length ?? 0) > 0 : !!c.output;
            if (!fits) continue;
            const cand: Candidate = {
                channel: `${d.interface}/${c.address}`,
                name: c.name || d.name || c.address,
                device: [d.name, d.type].filter(Boolean).join(' · '),
                type: c.type,
                rooms: (c.rooms ?? []).join(', '),
                sensors: c.sensors ?? [],
                output: c.output ?? null,
            };
            const text = [cand.channel, cand.name, cand.device, cand.type, cand.rooms].join(' ').toLowerCase();
            if (!q || text.includes(q)) out.push(cand);
        }
    }
    return out;
}

/** The channel of a datapoint: "Interface/ADDRESS:CH" of "Interface/ADDRESS:CH/PARAMETER". */
export function channelOf(datapoint: string): string {
    const i = datapoint.lastIndexOf('/');
    return i < 0 ? datapoint : datapoint.slice(0, i);
}

/** The device of a datapoint or a channel: "Interface/ADDRESS". What a device reports about itself - battery, reachability, tamper contact - is the device's, whichever channel is asked. */
export function deviceOf(ref: string): string {
    const i = ref.indexOf(':');
    return i < 0 ? ref : ref.slice(0, i);
}

// --- control devices ---

export function controlActionLabel(action: string, t: T): string {
    switch (action) {
        case 'arm_full':
            return t('Full protection');
        case 'arm_perimeter':
            return t('Perimeter');
        case 'disarm':
            return t('Disarm');
        case 'panic':
            return t('Panic');
    }
    return action;
}

/** What a press of a datapoint can do: a keypad's lock arms, its unlock disarms, a key does whatever is chosen. */
export function controlActions(datapoint: string): string[] {
    if (datapoint.endsWith('/PRESS_LOCK')) return ['arm_full', 'arm_perimeter'];
    if (datapoint.endsWith('/PRESS_UNLOCK')) return ['disarm'];
    return [...CONTROL_ACTIONS];
}

/** A control device's state: in order, or what its device reports about itself. */
export function controlState(c: ControlView, t: T): {text: string; look: 'quiet' | 'trouble'} {
    if (c.unreachable) return {text: t('unreachable'), look: 'trouble'};
    if (c.tamper) return {text: t('tamper'), look: 'trouble'};
    return {text: t('ready'), look: 'quiet'};
}

/** One thing the control picker offers: a key, or a code of a keypad with its lock and its unlock. */
export interface ControlCandidate {
    /** What tells the entries apart: the key's datapoint, or the code's lock datapoint. */
    id: string;
    name: string;
    device: string;
    rooms: string;
    /** The code's number on its keypad; 0 for a key. */
    code: number;
    /** The datapoints: a key has one press; a code's lock arms and its unlock disarms. */
    press: string;
    lock: string;
    unlock: string;
}

/** The keys and the keypad codes of the system's devices that can be control devices, those a search names. */
export function controlCandidates(devices: Device[], query: string, t: T): ControlCandidate[] {
    const q = query.trim().toLowerCase();
    const out: ControlCandidate[] = [];
    const add = (c: ControlCandidate, more: string) => {
        const text = [c.id, c.name, c.device, c.rooms, more].join(' ').toLowerCase();
        if (!q || text.includes(q)) out.push(c);
    };
    for (const d of devices) {
        const device = [d.name, d.type].filter(Boolean).join(' · ');
        // a keypad: the lock and the unlock of one code are two channels, offered as one entry
        const codes = new Map<number, {lock: string; unlock: string; rooms: string}>();
        for (const c of d.channels) {
            for (const p of c.controls ?? []) {
                const datapoint = `${d.interface}/${c.address}/${p.datapoint}`;
                const rooms = (c.rooms ?? []).join(', ');
                if (!p.code) {
                    add({id: datapoint, name: c.name || d.name || c.address, device, rooms, code: 0, press: datapoint, lock: '', unlock: ''}, c.type);
                    continue;
                }
                const code = codes.get(p.code) ?? {lock: '', unlock: '', rooms};
                if (p.action === 'disarm') code.unlock = datapoint;
                else code.lock = datapoint;
                codes.set(p.code, code);
            }
        }
        for (const [n, code] of [...codes].sort((a, b) => a[0] - b[0])) {
            if (!code.lock || !code.unlock) continue;
            add({id: code.lock, name: t('{name}, code {n}', {name: d.name || d.address, n}), device, rooms: code.rooms, code: n, press: '', lock: code.lock, unlock: code.unlock}, 'keypad');
        }
    }
    return out;
}

/** The control devices a picked entry becomes: a key with the action chosen; a code's lock arming at the level chosen and its unlock disarming. */
export function controlsFromCandidate(c: ControlCandidate, name: string, action: string): ControlConfig[] {
    const n = name.trim();
    if (!c.code) return [{datapoint: c.press, name: n, action}];
    return [
        {datapoint: c.lock, name: n, action: action === 'arm_perimeter' ? 'arm_perimeter' : 'arm_full'},
        {datapoint: c.unlock, name: n, action: 'disarm'},
    ];
}

/** Why a channel cannot be a control device of an area: it is one already, or a sensor of some area (a key is one or the other). '' when it can. */
export function controlTaken(areas: Area[], key: string, datapoints: string[], t: T): string {
    const own = areas.find((a) => a.key === key);
    if (own && datapoints.some((dp) => own.config.controls.some((c) => c.datapoint === dp))) return t('is a control device of this area');
    for (const a of areas) {
        if (datapoints.some((dp) => a.config.sensors.some((s) => channelOf(s.datapoint) === channelOf(dp)))) return t('is a sensor of the area {name}', {name: a.name});
    }
    return '';
}

/** Why a channel cannot be a sensor: it is a control device of some area. '' when it can. */
export function sensorTakenByControl(areas: Area[], channel: string, t: T): string {
    const a = areas.find((x) => x.config.controls.some((c) => channelOf(c.datapoint) === channel));
    return a ? t('is a control device of the area {name}', {name: a.name}) : '';
}

// --- outputs ---

export function outputTypeLabel(type: string, t: T): string {
    switch (type) {
        case 'siren':
            return t('Siren');
        case 'light':
            return t('Light');
        case 'switch':
            return t('Switch');
        case 'player':
            return t('MP3 player');
    }
    return type;
}

/** Whether an output type counts as acoustic only: on for the alarm duration at most, never at a silent alarm. */
export const acousticType = (type: string) => type === 'switch' || type === 'player';

/** The highest sound file number a player is given (its list: the device's own sound, files 1 to 252, random). */
export const MAX_SOUND = 253;

/** What an output does right now, as one word, and how it looks. */
export function outputState(o: OutputView, t: T): {text: string; look: 'quiet' | 'active' | 'trouble' | 'test'} {
    if (o.failed) return {text: t('failed'), look: 'trouble'};
    if (o.unreachable) return {text: t('unreachable'), look: 'trouble'};
    if (o.testing) return {text: t('test running'), look: 'test'};
    if (o.acoustic && o.optical) return {text: t('sound and light'), look: 'active'};
    if (o.acoustic) return {text: t('sounding'), look: 'active'};
    if (o.optical) return {text: t('light on'), look: 'active'};
    return {text: t('off'), look: 'quiet'};
}

/** Whether an area's outputs can be tested: disarmed, and no alarm running. */
export const canTest = (area: Area) => area.status === 'DISARMED' && !area.sounding && !area.lit && !area.silenced;

/** A new output on a channel, with what its kind usually reacts to. */
export function newOutput(channel: string, name: string, choice: OutputChoice): OutputConfig {
    const type = choice.types[0] ?? 'switch';
    const on = type === 'player' ? ['intrusion', 'panic'] : [...ALARM_KINDS];
    return {channel, name, type, on, not_when_silent: false, confirm: false, prealarm: false, values: {}};
}

/** Puts an output's settings right for its type. */
export function fitOutput(o: OutputConfig): OutputConfig {
    const out = {...o, on: [...o.on], values: {...o.values}};
    if (out.type !== 'siren') {
        out.confirm = false;
        delete out.values.ACOUSTIC_ALARM_SELECTION;
        delete out.values.OPTICAL_ALARM_SELECTION;
    } else {
        delete out.values.LEVEL;
    }
    if (out.type !== 'player') {
        delete out.values.SOUNDFILE;
        delete out.values.DURATION_VALUE;
    }
    if (acousticType(out.type)) out.not_when_silent = false;
    return out;
}

/** The entries of a siren's list a person chooses from: without the one that switches it off. */
export function choices(list: string[] | undefined): string[] {
    return (list ?? []).filter((v) => !v.startsWith('DISABLE_'));
}

/** An entry of a device's list in words: FREQUENCY_RISING becomes "Frequency rising". */
export function entryLabel(entry: string): string {
    const s = entry.replace(/_/g, ' ').toLowerCase();
    return s.charAt(0).toUpperCase() + s.slice(1);
}

// --- the areas' settings ---

/** The limits of an area's settings (the model's). */
export const LIMITS = {
    areas: 8,
    name: 80,
    delay: 300,
    alarmMin: 20,
    alarmMax: 600,
    lightMin: 60,
    lightMax: 3600,
    alarmsMax: 10,
    preDurationMin: 10,
    preDurationMax: 1800,
    cooldownMax: 3600,
    windowMin: 10,
    windowMax: 600,
    sustainMin: 30,
    sustainMax: 1800,
};

/** The pre-alarm's defaults. */
export function newPrealarm(): PrealarmConfig {
    return {duration: 300, cooldown: 300, escalate: false, window: 120, sustain: 180};
}

/** A new area with the defaults. */
export function newArea(): AreaConfig {
    return {
        key: '',
        name: '',
        exit_delay: {perimeter: 0, full: 30},
        entry_delay: 30,
        alarm_duration: 180,
        light_duration: 3600,
        alarms_per_arming: 3,
        silent: false,
        unreachable_is_alarm: false,
        rpc_may_arm: false,
        controls_may_bypass: false,
        prealarm: newPrealarm(),
        sensors: [],
        outputs: [],
        controls: [],
    };
}

export function cloneArea(a: AreaConfig): AreaConfig {
    return JSON.parse(JSON.stringify(a)) as AreaConfig;
}

const whole = (n: number, min: number, max: number) => Number.isInteger(n) && n >= min && n <= max;

/** What is wrong with an area's settings, by field; empty when nothing is. */
export function checkArea(a: AreaConfig, others: string[], t: T): Record<string, string> {
    const bad: Record<string, string> = {};
    const name = a.name.trim();
    if (!name) bad.name = t('A name is needed.');
    else if ([...name].length > LIMITS.name) bad.name = t('At most {n} characters.', {n: LIMITS.name});
    else if (others.some((o) => o.toLowerCase() === name.toLowerCase())) bad.name = t('An area with this name exists.');
    const range = (min: number, max: number) => t('A whole number from {min} to {max}.', {min, max});
    if (!whole(a.exit_delay.perimeter, 0, LIMITS.delay)) bad.exit_perimeter = range(0, LIMITS.delay);
    if (!whole(a.exit_delay.full, 0, LIMITS.delay)) bad.exit_full = range(0, LIMITS.delay);
    if (!whole(a.entry_delay, 0, LIMITS.delay)) bad.entry_delay = range(0, LIMITS.delay);
    if (!whole(a.alarm_duration, LIMITS.alarmMin, LIMITS.alarmMax)) bad.alarm_duration = range(LIMITS.alarmMin, LIMITS.alarmMax);
    if (!whole(a.light_duration / 60, LIMITS.lightMin / 60, LIMITS.lightMax / 60)) bad.light_duration = range(LIMITS.lightMin / 60, LIMITS.lightMax / 60);
    else if (a.light_duration < a.alarm_duration) bad.light_duration = t('Not shorter than the alarm duration.');
    if (!whole(a.alarms_per_arming, 1, LIMITS.alarmsMax)) bad.alarms_per_arming = range(1, LIMITS.alarmsMax);
    const p = a.prealarm;
    if (!whole(p.duration, LIMITS.preDurationMin, LIMITS.preDurationMax)) bad.pre_duration = range(LIMITS.preDurationMin, LIMITS.preDurationMax);
    else if (p.duration > a.alarm_duration && a.outputs.some((o) => o.prealarm && acousticType(o.type)))
        bad.pre_duration = t('Not longer than the alarm duration while a switch or an MP3 player is on at a pre-alarm.');
    if (!whole(p.cooldown, 0, LIMITS.cooldownMax)) bad.pre_cooldown = range(0, LIMITS.cooldownMax);
    if (!whole(p.window, LIMITS.windowMin, LIMITS.windowMax)) bad.pre_window = range(LIMITS.windowMin, LIMITS.windowMax);
    if (!(p.sustain === 0 || whole(p.sustain, LIMITS.sustainMin, LIMITS.sustainMax))) bad.pre_sustain = t('0 (never), or a whole number from {min} to {max}.', {min: LIMITS.sustainMin, max: LIMITS.sustainMax});
    return bad;
}

/** The area that is shown where a tab shows one: the one the address names, else the first. */
export function pickArea(areas: Area[], key: string): Area | null {
    return areas.find((a) => a.key === key) ?? areas[0] ?? null;
}

// --- warnings ---

export type WarningKind = 'state' | 'interface' | 'output' | 'tamper' | 'unreachable' | 'battery' | 'unknown' | 'file';

export interface Warning {
    kind: WarningKind;
    /** The area's name ('' for what is not an area's). */
    area: string;
    text: string;
}

/** Everything that is not in order, the gravest first: what keeps the alarm system from working before what only wants attention. */
export function warnings(o: Overview, t: T): Warning[] {
    const out: Warning[] = [];
    const add = (kind: WarningKind, area: string, text: string) => out.push({kind, area, text});
    for (const f of o.bad_files) add('file', '', t('The file {path} is not used: {error}', {path: f.path, error: f.error}));
    for (const a of o.areas) {
        if (a.state_lost) add('state', a.name, t('The state that was kept could not be read: the area started disarmed.'));
        if (a.unsaved) add('state', a.name, t('The state could not be written: {error}', {error: a.unsaved}));
        for (const i of a.interfaces_down) add('interface', a.name, t('The interface {name} is not connected: its sensors are not watched.', {name: i}));
    }
    const seen = new Set<string>();
    const once = (key: string) => (seen.has(key) ? false : (seen.add(key), true));
    for (const a of o.areas) {
        for (const x of a.outputs) {
            if (x.failed) add('output', a.name, t('{name}: the last command failed ({error})', {name: x.label, error: x.failed}));
            else if (x.unreachable && once('u' + deviceOf(x.channel))) add('unreachable', a.name, t('{name} is unreachable', {name: x.label}));
        }
    }
    for (const a of o.areas) {
        for (const s of a.sensors) {
            if (s.tamper && once('t' + deviceOf(s.datapoint))) add('tamper', a.name, t('{name}: tamper contact open', {name: s.label}));
        }
    }
    for (const a of o.areas) {
        for (const s of a.sensors) {
            if (s.unreachable && once('u' + deviceOf(s.datapoint))) add('unreachable', a.name, t('{name} is unreachable', {name: s.label}));
        }
    }
    // the control devices: what they report is never an alarm, and worth knowing all the same
    for (const a of o.areas) {
        for (const c of a.controls) {
            if (c.tamper && once('t' + deviceOf(c.datapoint))) add('tamper', a.name, t('{name}: tamper contact open', {name: c.label}));
            if (c.unreachable && once('u' + deviceOf(c.datapoint))) add('unreachable', a.name, t('{name} is unreachable', {name: c.label}));
        }
    }
    for (const a of o.areas) {
        for (const s of a.sensors) {
            if (!s.known && !s.unreachable && !a.interfaces_down.length && once('k' + s.datapoint)) add('unknown', a.name, t('{name}: no value yet', {name: s.label}));
        }
    }
    for (const a of o.areas) {
        for (const s of a.sensors) {
            if (s.low_battery && once('b' + deviceOf(s.datapoint))) add('battery', a.name, t('{name}: battery low', {name: s.label}));
        }
        for (const x of a.outputs) {
            if (x.low_battery && once('b' + deviceOf(x.channel))) add('battery', a.name, t('{name}: battery low', {name: x.label}));
        }
        for (const c of a.controls) {
            if (c.low_battery && once('b' + deviceOf(c.datapoint))) add('battery', a.name, t('{name}: battery low', {name: c.label}));
        }
    }
    return out;
}

/** How many areas have an alarm that is not acknowledged. */
export const openAlarms = (o: Overview | null) => (o ? o.areas.filter((a) => a.alarm !== null).length : 0);

// --- the log ---

export type LogCategory = 'alarm' | 'arming' | 'trouble' | 'settings';

const CATEGORIES: Record<string, LogCategory> = {
    alarm: 'alarm',
    alarm_more: 'alarm',
    alarm_not_sounded: 'alarm',
    alarm_duration_over: 'alarm',
    light_duration_over: 'alarm',
    silenced: 'alarm',
    acknowledged: 'alarm',
    entry_delay: 'alarm',
    exit_delay: 'arming',
    armed: 'arming',
    disarmed: 'arming',
    refused: 'arming',
    bypassed: 'arming',
    waiting: 'arming',
    watched: 'arming',
    config_changed: 'settings',
    output_test: 'settings',
    resumed: 'settings',
    prealarm: 'alarm',
    prealarm_over: 'alarm',
    prealarm_escalated: 'alarm',
};

/**
 * A rule for the addon that sends messages (lite-addon-notify): a condition on one datapoint of
 * an area's device (the interface "Alarm"), what the message says, how urgent it is, and whether
 * the rule also says when it is over. The page hands it to Notify's form ready-made; the user
 * only chooses the channels there.
 */
export interface NotifyRule {
    id: string;
    /** What the rule is for, as the page lists it: "An alarm, with its kind and the sensor". */
    what: string;
    /** The rule's name in Notify, after the area's: "Alarm". */
    name: string;
    datapoint: string;
    /** Notify's operators: true, false, or equal to an entry of the datapoint's list. */
    op: 'true' | 'false' | 'eq';
    value?: string;
    /** Only after the condition held for that many seconds. */
    for_s?: number;
    /** The condition in words. */
    condition: string;
    /**
     * What the message says, in the page's language. {KEY} is another datapoint of the area's
     * device when the rule fires, {KEY|A=x} with a word for its value (Notify's placeholders).
     */
    label: string;
    priority: 'high' | 'normal';
    /** Also say when it is over - an alarm's message closes when the alarm is acknowledged. */
    resolved: boolean;
    /** An alarm: sent during Notify's quiet hours too. */
    urgent: boolean;
}

/** The rules the page offers, most wanted first. Each is one datapoint rule in Notify. */
export function notifyRules(t: T): NotifyRule[] {
    const sensor = `{ALARM_SENSOR|=${t('no sensor named')}}`;
    // the kind by its list entry's name, and by its number: right after a restart of the system
    // Notify may not have read the list yet and says the number
    const words = [t('Alarm'), t('Intrusion'), t('Tamper'), t('Panic'), t('Hazard')];
    const kinds = `{ALARM_KIND|${['NONE', 'INTRUSION', 'TAMPER', 'PANIC', 'HAZARD'].map((name, n) => `${name}=${words[n]}|${n}=${words[n]}`).join('|')}}`;
    const alarm = {priority: 'high', resolved: true, urgent: true} as const;
    const state = {priority: 'normal', resolved: false, urgent: false} as const;
    return [
        {id: 'alarm', what: t('An alarm, with its kind and the sensor that raised it'), name: t('Alarm'), datapoint: 'ALARM', op: 'true', condition: t('is true'), label: `${kinds}: ${sensor}`, ...alarm},
        {id: 'panic', what: t('A panic alarm only'), name: t('Panic alarm'), datapoint: 'ALARM_KIND', op: 'eq', value: 'PANIC', condition: t('is equal to {value}', {value: 'PANIC'}), label: `${t('Panic')}: ${sensor}`, ...alarm},
        {id: 'tamper', what: t('A tamper alarm only'), name: t('Tamper alarm'), datapoint: 'ALARM_KIND', op: 'eq', value: 'TAMPER', condition: t('is equal to {value}', {value: 'TAMPER'}), label: `${t('Tamper')}: ${sensor}`, ...alarm},
        {id: 'full', what: t('Armed: full protection'), name: t('Full protection'), datapoint: 'STATE', op: 'eq', value: 'ARMED_FULL', condition: t('is equal to {value}', {value: 'ARMED_FULL'}), label: t('Armed: full protection'), ...state},
        {id: 'perimeter', what: t('Armed: perimeter'), name: t('Perimeter'), datapoint: 'STATE', op: 'eq', value: 'ARMED_PERIMETER', condition: t('is equal to {value}', {value: 'ARMED_PERIMETER'}), label: t('Armed: perimeter'), ...state},
        {id: 'disarmed', what: t('Disarmed'), name: t('Disarmed'), datapoint: 'STATE', op: 'eq', value: 'DISARMED', condition: t('is equal to {value}', {value: 'DISARMED'}), label: t('Disarmed'), ...state},
        {
            id: 'not-ready',
            what: t('Not ready for ten minutes (a window left open); the time can be changed in Notify'),
            name: t('Not ready'),
            datapoint: 'READY',
            op: 'false',
            for_s: 600,
            condition: t('is false for {time}', {time: span(600, t)}),
            label: t('Not ready: {n} sensors open', {n: '{OPEN_SENSORS}'}),
            priority: 'normal',
            resolved: true,
            urgent: false,
        },
        {id: 'prealarm', what: t('A pre-alarm: somebody outside while nobody is home'), name: t('Pre-alarm'), datapoint: 'PREALARM', op: 'true', condition: t('is true'), label: t('Pre-alarm'), priority: 'normal', resolved: true, urgent: false},
    ];
}

/** Notify's page, and the view of the system's shell that shows it. */
export const NOTIFY_PAGE = '/addons/notify/';
export const NOTIFY_NAV = '/nav/notify/';
/** Where a page inside the shell leaves a rule for Notify: the shell gives a frame no hash. */
export const NOTIFY_HANDOVER = 'notify.rule-new';
/** The first version of Notify that takes a rule made ready by a link. */
export const NOTIFY_MIN = '0.2.0';
/** Where the messages of an area's rules lead: the alarm system in the system's shell. */
export const ALARM_NAV = '/nav/alarm/';

/**
 * A rule for an area as Notify's link takes it (`#rule-new?…`): the datapoint, the condition,
 * the text, the name, how it is delivered. Every rule reports every time - an alarm five minutes
 * after the last one is an alarm.
 */
export function notifyQuery(rule: NotifyRule, area: {key: string; name: string}): string {
    const q = new URLSearchParams({interface: 'Alarm', address: areaDevice(area.key), key: rule.datapoint, op: rule.op});
    if (rule.value !== undefined) q.set('value', rule.value);
    if (rule.for_s) q.set('for_s', String(rule.for_s));
    q.set('label', rule.label);
    q.set('link', ALARM_NAV);
    q.set('name', `${area.name}: ${rule.name}`.slice(0, 64));
    q.set('priority', rule.priority);
    q.set('resolved', rule.resolved ? '1' : '0');
    q.set('every_time', '1');
    if (rule.urgent) q.set('ignore_quiet', '1');
    return q.toString();
}

/** The link that opens Notify's rule form with the rule filled in, on Notify's page by itself. */
export function notifyLink(rule: NotifyRule, area: {key: string; name: string}): string {
    return `${NOTIFY_PAGE}#rule-new?${notifyQuery(rule, area)}`;
}

/**
 * Whether the installed Notify takes a rule from a link: true from NOTIFY_MIN on, false below,
 * undefined when its version is not known (it does not answer, or the user may not ask it).
 * A build without a release number (0.0.0-…) is a development build and takes it.
 */
export function notifySupports(version: string | undefined): boolean | undefined {
    const m = /^(\d+)\.(\d+)\.(\d+)/.exec(version ?? '');
    if (!m) return undefined;
    const have = [Number(m[1]), Number(m[2]), Number(m[3])];
    if (have.every((n) => n === 0)) return true;
    const want = NOTIFY_MIN.split('.').map(Number);
    for (let i = 0; i < 3; i++) if (have[i] !== want[i]) return have[i]! > want[i]!;
    return true;
}

/**
 * Opens Notify's rule form for a rule. Inside the system's shell the rule is left in the session
 * storage and the shell shows Notify (true: the caller's link must not be followed); on the page
 * by itself the link is the way (false).
 */
export function handOver(query: string, win: Pick<Window, 'top' | 'self' | 'sessionStorage' | 'location'> = window): boolean {
    try {
        const top = win.top;
        if (!top || top === win.self || top.location.origin !== win.location.origin) return false;
        win.sessionStorage.setItem(NOTIFY_HANDOVER, '?' + query);
        top.location.assign(NOTIFY_NAV);
        return true;
    } catch {
        // a frame of another origin, or no session storage: the link
        return false;
    }
}

/** An area's device on the interface "Alarm", as a rule's form asks for it. */
export function areaDevice(key: string): string {
    return `area-${key}:1`;
}

/** What an entry is about: alarms, arming, trouble, or settings. */
export function logCategory(event: string): LogCategory {
    return CATEGORIES[event] ?? 'trouble';
}

/**
 * Why a command was refused, in words. The engine's log says it in its own (`arm full: not ready`);
 * a reason the page does not know is shown as the engine wrote it.
 */
export function refusalText(detail: string, names: string, t: T): string {
    for (const level of ['perimeter', 'full']) {
        if (detail === `arm ${level}: not ready`) return t('{level} refused - not ready: {names}', {level: levelLabel(level, t), names});
        if (detail === `arm ${level}: armed at the other level`) return t('{level} refused: armed at the other level', {level: levelLabel(level, t)});
        if (detail === `arm ${level}: not allowed for this source`) return t('{level} refused: not allowed for this source', {level: levelLabel(level, t)});
    }
    switch (detail) {
        case 'disarm: not allowed for this source':
            return t('Disarming refused: not allowed for this source');
        case 'silence: not allowed for this source':
            return t('Silencing refused: not allowed for this source');
        case 'acknowledge: not allowed for this source':
            return t('Acknowledging refused: not allowed for this source');
        case 'test: not allowed for this source':
            return t('Test refused - not allowed for this source: {names}', {names});
        case 'test: only while disarmed and no alarm is running':
            return t('Test refused - only while disarmed and no alarm is running: {names}', {names});
    }
    return t('Refused: {detail}', {detail});
}

/** A refusal that came again and again: its words, and how often in how long. */
function repeats(e: LogEntry, text: string, t: T): string {
    if (!e.repeated) return text;
    const seconds = Math.max(1, Math.round((Date.parse(e.time) - Date.parse(e.since ?? e.time)) / 1000) || 1);
    if (e.repeated === 1) return t('{text} (repeated once in {span})', {text, span: span(seconds, t)});
    return t('{text} (repeated {count} times in {span})', {text, count: e.repeated, span: span(seconds, t)});
}

/** What an entry says, in words. */
export function logText(e: LogEntry, t: T): string {
    const names = (e.sensors ?? []).join(', ');
    switch (e.event) {
        case 'exit_delay':
            return t('Exit delay started');
        case 'armed':
            return e.status === 'ARMED_PERIMETER' || e.status === 'ARMED_FULL' ? t('Armed: {status}', {status: statusLabel(e.status, t)}) : t('Armed');
        case 'disarmed':
            return t('Disarmed');
        case 'refused':
            return repeats(e, refusalText(e.detail ?? '', names, t), t);
        case 'bypassed':
            return t('Armed anyway - bypassed: {names}', {names});
        case 'waiting':
            return t('Not in order at arming, watched once it is: {names}', {names});
        case 'watched':
            return t('Watched again: {names}', {names});
        case 'entry_delay':
            return t('Entry delay started: {names}', {names});
        case 'alarm':
            return t('Alarm ({kind}): {names}', {kind: alarmKindLabel(e.kind ?? '', t), names});
        case 'alarm_more':
            return t('Further activation ({kind}): {names}', {kind: alarmKindLabel(e.kind ?? '', t), names});
        case 'alarm_not_sounded':
            return t('Activation without a new signal ({kind}): {names}', {kind: alarmKindLabel(e.kind ?? '', t), names});
        case 'alarm_duration_over':
            return t('The alarm duration is over');
        case 'light_duration_over':
            return t('The light duration is over');
        case 'silenced':
            return t('Siren silenced');
        case 'acknowledged':
            return t('Alarm acknowledged');
        case 'tamper':
            return t('Tamper contact open: {names}', {names});
        case 'tamper_end':
            return t('Tamper contact closed: {names}', {names});
        case 'unreachable':
            return t('Unreachable: {names}', {names});
        case 'reachable':
            return t('Reachable again: {names}', {names});
        case 'low_battery':
            return t('Battery low: {names}', {names});
        case 'battery_ok':
            return t('Battery in order again: {names}', {names});
        case 'interface_down':
            return t('Interface not connected: {names}', {names});
        case 'interface_up':
            return t('Interface connected again: {names}', {names});
        case 'output_failed':
            return t('Output failed: {names} ({detail})', {names, detail: e.detail ?? ''});
        case 'output_ok':
            return t('Output answers again: {names}', {names});
        case 'output_test':
            return t('Output tested: {names}', {names});
        case 'resumed':
            return t('The service started');
        case 'state_lost':
            return t('The state that was kept could not be read');
        case 'config_changed':
            return t('The settings were changed');
        case 'prealarm':
            return t('Pre-alarm: {names}', {names});
        case 'prealarm_over':
            return t('The pre-alarm is over');
        case 'prealarm_escalated':
            return t('The pre-alarm becomes an alarm: {names} ({detail})', {names, detail: escalationText(e.detail ?? '', t)});
    }
    return e.event;
}

/** Why a pre-alarm became an alarm, in words: "a second outdoor sensor within 2min" or "active for 3min". */
export function escalationText(detail: string, t: T): string {
    let m = /^a second outdoor sensor within (.+)$/.exec(detail);
    if (m) return t('a second outdoor sensor within {time}', {time: m[1]!});
    m = /^active for (.+)$/.exec(detail);
    if (m) return t('active for {time}', {time: m[1]!});
    return detail;
}

/** Who gave a command: "user:anna" becomes "anna", a control device and an interface client say what they are. */
export function sourceLabel(source: string | undefined, t: T): string {
    if (!source) return '';
    const i = source.indexOf(':');
    const kind = i < 0 ? source : source.slice(0, i);
    const name = i < 0 ? '' : source.slice(i + 1);
    switch (kind) {
        case 'user':
            return name || t('a person on the page');
        case 'device':
            return name ? t('control device {name}', {name}) : t('a control device');
        case 'rpc':
            return name ? t('interface client {name}', {name}) : t('an interface client');
    }
    return source;
}

/** The entries of a category ('' for all). */
export function filterLog(list: LogEntry[], category: string): LogEntry[] {
    return category ? list.filter((e) => logCategory(e.event) === category) : list;
}

function csvCell(v: string): string {
    // a cell a spreadsheet would run as a formula is text
    const s = /^[=+\-@\t\r]/.test(v) ? "'" + v : v;
    return /[",\n\r;]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}

/** The log as a CSV file's text. */
export function logCsv(list: LogEntry[], t: T): string {
    const rows = [[t('Time'), t('Area'), t('Event'), t('By'), t('State')]];
    for (const e of list) rows.push([e.time, e.area_name, logText(e, t), sourceLabel(e.source, t), statusLabel(e.status, t)]);
    return rows.map((r) => r.map(csvCell).join(',')).join('\r\n') + '\r\n';
}

// --- refusals ---

/** What a refusal of the addon says, in the page's language where the page knows the code. */
export function errorText(code: string, fallback: string, t: T): string {
    switch (code) {
        case 'already-armed':
            return t('The area is armed at the other level: disarm first.');
        case 'not-disarmed':
            return t('Only while the area is disarmed and no alarm is running.');
        case 'forbidden':
            return t('This login may not do that.');
        case 'session-invalid':
            return t('The login has expired: log in to the system again.');
        case 'name-taken':
            return t('An area with this name exists.');
        case 'system-unreachable':
            return t('The system does not answer: the devices could not be checked. Nothing was saved.');
        case 'not-found':
            return t('This is not there any more.');
    }
    return fallback;
}

/** What saving an area answered: nothing when it went through, else why not. */
export interface SaveResult {
    error?: string;
    problems?: Problem[];
}

/** The problem the devices have with a sensor, an output or a control device of a save, '' for none. */
export function problemAt(result: SaveResult | null, ref: string): string {
    const p = result?.problems?.find((x) => x.sensor === ref || x.output === ref || x.control === ref);
    return p ? p.error : '';
}
