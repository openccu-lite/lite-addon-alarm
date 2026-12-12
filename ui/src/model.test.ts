import {describe, expect, it} from 'vitest';

import {MESSAGES} from './messages.js';
import * as m from './model.js';
import type {Area, AreaConfig, ControlView, Device, LogEntry, OutputView, Overview, SensorView, T} from './model.js';

// the texts as the page shows them in English, with their values filled in
const t: T = (key, params, count) => {
    const e = (MESSAGES[key] as {en: string | {one: string; other: string}} | undefined)?.en;
    if (e === undefined) throw new Error(`no message "${key}"`);
    let text = typeof e === 'string' ? e : count === 1 ? e.one : e.other;
    for (const [k, v] of Object.entries(params ?? {})) text = text.replaceAll(`{${k}}`, String(v));
    return text;
};

const NOW = Date.parse('2026-11-28T20:00:00Z');

function sensor(over: Partial<SensorView> = {}): SensorView {
    return {datapoint: 'HmIP-RF/A:1/STATE', label: 'Haustür', kind: 'door', known: true, active: false, tamper: false, unreachable: false, low_battery: false, bypassed: false, waiting: false, ...over};
}
function output(over: Partial<OutputView> = {}): OutputView {
    return {channel: 'HmIP-RF/B:3', label: 'Sirene', type: 'siren', acoustic: false, optical: false, testing: false, unreachable: false, low_battery: false, ...over};
}
function control(over: Partial<ControlView> = {}): ControlView {
    return {datapoint: 'HmIP-RF/K:1/PRESS_SHORT', label: 'Schlüsselbund', action: 'arm_full', tamper: false, unreachable: false, low_battery: false, ...over};
}
function area(over: Partial<Area> = {}): Area {
    return {
        key: 'haus', name: 'Haus', status: 'DISARMED', level: '', delay: 0, blockers: {perimeter: [], full: []}, alarm: null, sounding: false, lit: false, silenced: false,
        sensors: [], outputs: [], controls: [], interfaces_down: [], state_lost: false, config: {...m.newArea(), key: 'haus', name: 'Haus'}, ...over,
    };
}
function overview(areas: Area[], over: Partial<Overview> = {}): Overview {
    return {rev: 1, now: new Date(NOW).toISOString(), version: '1', rights: 'admin', user: 'anna', max_areas: 8, areas, bad_files: [], log: [], ...over};
}

describe('the states', () => {
    it('have a colour and a word each', () => {
        expect(['DISARMED', 'ARMING', 'ARMED_PERIMETER', 'ARMED_FULL', 'ENTRY_DELAY', 'TRIGGERED', 'nonsense'].map(m.toneOf)).toEqual(['disarmed', 'arming', 'perimeter', 'full', 'entry', 'alarm', 'disarmed']);
        expect(['DISARMED', 'ARMING', 'ARMED_PERIMETER', 'ARMED_FULL', 'ENTRY_DELAY', 'TRIGGERED'].map((s) => m.statusLabel(s, t))).toEqual(['Disarmed', 'Exit delay', 'Perimeter', 'Full protection', 'Entry delay', 'Alarm']);
        expect([m.levelLabel('perimeter', t), m.levelLabel('full', t)]).toEqual(['Perimeter', 'Full protection']);
        expect([m.levelGloss('perimeter', t), m.levelGloss('full', t)]).toEqual(['at home - doors and windows', 'away - all sensors']);
    });
    it('say what they mean right now', () => {
        const gloss = (over: Partial<Area>) => m.statusGloss(area(over), t);
        expect(gloss({})).toBe('Hazard and panic sensors only');
        expect(gloss({status: 'ARMING', level: 'full'})).toBe('Full protection in a moment - leave now');
        expect(gloss({status: 'ARMED_PERIMETER', level: 'perimeter'})).toBe('at home - doors and windows');
        expect(gloss({status: 'ARMED_FULL', level: 'full'})).toBe('away - all sensors');
        expect(gloss({status: 'ENTRY_DELAY', level: 'full'})).toBe('Disarm now - the alarm follows');
        expect(gloss({status: 'TRIGGERED', level: 'full'})).toBe('Full protection');
        expect(gloss({status: 'TRIGGERED', level: ''})).toBe('Disarmed');
        expect(gloss({status: 'TRIGGERED', level: 'full', silenced: true})).toBe('Silenced - the alarm is still noted');
    });
});

describe('time', () => {
    it('counts a delay down against the daemon\'s clock', () => {
        const deadline = new Date(NOW + 24_400).toISOString();
        expect(m.secondsLeft(deadline, NOW)).toBeCloseTo(24.4);
        expect(m.secondsLeft(deadline, NOW + 30_000)).toBe(0);
        expect(m.secondsLeft(undefined, NOW)).toBe(0);
        expect(m.secondsLeft('nonsense', NOW)).toBe(0);
        expect(m.fractionLeft(deadline, 30, NOW)).toBeCloseTo(24.4 / 30);
        // (a clock that is behind never shows more than all of the delay)
        expect(m.fractionLeft(deadline, 30, NOW - 60_000)).toBe(1);
        expect(m.fractionLeft(deadline, 0, NOW)).toBe(0);
        expect(m.fractionLeft(undefined, 30, NOW)).toBe(0);
        expect([24.4, 24, 0.2, 0, -3, 125, 600].map(m.countdown)).toEqual(['0:25', '0:24', '0:01', '0:00', '0:00', '2:05', '10:00']);
        expect(m.counting(area({status: 'ARMING'}))).toBe(true);
        expect(m.counting(area({status: 'ENTRY_DELAY'}))).toBe(true);
        expect(m.counting(area({status: 'ARMED_FULL'}))).toBe(false);
    });
    it('writes a time of day, with the date when it is another day\'s', () => {
        const at = new Date(2026, 10, 28, 21, 14, 5);
        const now = new Date(2026, 10, 28, 23, 0, 0).getTime();
        expect(m.clock(at.toISOString(), 'de', now)).toBe('21:14:05');
        expect(m.clock(at.toISOString(), 'en', now)).toBe('21:14:05');
        expect(m.clock(at.toISOString(), 'de', now + 86_400_000)).toBe('28.11.2026 21:14:05');
        expect(m.clock(at.toISOString(), 'en', now + 86_400_000)).toBe('28/11/2026 21:14:05');
        expect(m.clock(new Date(2025, 10, 28, 21, 14, 5).toISOString(), 'en', now)).toBe('28/11/2025 21:14:05');
        expect(m.clock(new Date(2026, 9, 28, 21, 14, 5).toISOString(), 'en', now)).toBe('28/10/2026 21:14:05');
        expect(m.clock(undefined, 'de', now)).toBe('');
        expect(m.clock('nonsense', 'de', now)).toBe('');
    });
    it('says how long ago, and how long', () => {
        const ago = (s: number) => m.ago(new Date(NOW - s * 1000).toISOString(), NOW, t);
        expect([0, 12, 59, 60, 3599, 3600, 86399, 86400, 200000].map(ago)).toEqual(['0 s ago', '12 s ago', '59 s ago', '1 min ago', '59 min ago', '1 h ago', '23 h ago', '1 d ago', '2 d ago']);
        expect(ago(-5)).toBe('0 s ago');
        expect(m.ago(undefined, NOW, t)).toBe('');
        expect(m.ago('nonsense', NOW, t)).toBe('');
        expect([0, 30, 60, 90, 180, 3600, 3690, 7205].map((s) => m.span(s, t))).toEqual(['0 s', '30 s', '1 min', '1 min 30 s', '3 min', '1 h', '1 h 1 min 30 s', '2 h 5 s']);
    });
});

describe('readiness', () => {
    const open = {datapoint: 'HmIP-RF/W:1/STATE', label: 'Fenster Küche', reason: 'open'};
    const door = {datapoint: 'HmIP-RF/A:1/STATE', label: 'Haustür', reason: 'open'};
    const away = {datapoint: 'HmIP-RF/M:1/MOTION', label: 'Bewegung Flur', reason: 'unreachable'};
    it('says "ready", or how many sensors are in the way, and names them in the tooltip', () => {
        expect(m.readiness(area(), t)).toEqual({ready: true, text: 'Ready', title: 'Ready'});
        expect(m.readiness(area({blockers: {perimeter: [open], full: [open]}}), t)).toEqual({ready: false, text: 'Not ready: 1 sensor open', title: 'Fenster Küche (open)'});
        expect(m.readiness(area({blockers: {perimeter: [open, door], full: [open, door]}}), t).text).toBe('Not ready: 2 sensors open');
        expect(m.readiness(area({blockers: {perimeter: [open], full: [open, away]}}), t)).toEqual({ready: false, text: 'Not ready: 2 sensors not in order', title: 'Fenster Küche (open), Bewegung Flur (unreachable)'});
        // (what blocks the perimeter alone - a file can say so - is shown too)
        expect(m.readiness(area({blockers: {perimeter: [open, door], full: [away]}}), t).title).toBe('Fenster Küche (open), Haustür (open)');
        expect(m.readiness(area({blockers: {perimeter: [], full: [away]}}), t)).toEqual({ready: false, text: 'Full protection not ready: 1 sensor not in order', title: 'Bewegung Flur (unreachable)'});
        expect(m.readiness(area({blockers: {}}), t).ready).toBe(true);
        // a hazard alarm in a disarmed area: the area can still be armed
        expect(m.readiness(area({status: 'TRIGGERED', level: ''}), t).text).toBe('Ready');
    });
    it('says what is left out while the area is armed', () => {
        const armed = (sensors: SensorView[]) => m.readiness(area({status: 'ARMED_FULL', level: 'full', sensors}), t);
        expect(armed([sensor()])).toEqual({ready: true, text: 'All sensors are watched', title: 'All sensors are watched'});
        expect(armed([sensor({bypassed: true}), sensor({label: 'Fenster', bypassed: true})]).text).toBe('Bypassed: Haustür, Fenster');
        expect(armed([sensor({bypassed: true}), sensor({label: 'Bad', waiting: true})])).toMatchObject({ready: false, text: 'Bypassed: Haustür · Not watched yet: Bad'});
        expect(m.readiness(area({status: 'TRIGGERED', level: 'full', sensors: [sensor({waiting: true})]}), t).text).toBe('Not watched yet: Haustür');
    });
    it('knows the reasons and compares lists', () => {
        expect(['open', 'unknown', 'tamper', 'unreachable', 'interface', 'other'].map((r) => m.reasonLabel(r, t))).toEqual(['open', 'no value yet', 'tamper', 'unreachable', 'interface down', 'other']);
        expect(m.blockersOf(area({blockers: {full: [open]}}), 'full')).toEqual([open]);
        expect(m.blockersOf(area({blockers: {}}), 'full')).toEqual([]);
        expect(m.sameBlockers([open, door], [door, open])).toBe(true);
        expect(m.sameBlockers([open], [door])).toBe(false);
        expect(m.sameBlockers([], [])).toBe(true);
    });
});

describe('the alarm', () => {
    const memory = {first: {kind: 'intrusion', sensor: 'Haustür', at: '2026-11-28T20:00:00Z'}, more: [{kind: 'intrusion', sensor: 'Flur', at: '2026-11-28T20:00:01Z'}], dropped: 2};
    it('names its kind and its sensor', () => {
        expect(['intrusion', 'tamper', 'panic', 'hazard', 'x'].map((k) => m.alarmKindLabel(k, t))).toEqual(['Intrusion', 'Tamper', 'Panic', 'Hazard', 'x']);
        expect(m.activationName(memory.first, t)).toBe('Haustür');
        expect(m.activationName({kind: 'panic', sensor: 'panic (user:anna)', at: ''}, t)).toBe('Panic, from the page or over the interface');
        expect(m.furtherActivations(memory)).toBe(3);
    });
    it('can be silenced while it sounds or lights, and runs until its time is over', () => {
        expect(m.canSilence(area({sounding: true, outputs: [output({acoustic: true})]}))).toBe(true);
        expect(m.canSilence(area({lit: true, outputs: [output({optical: true})]}))).toBe(true);
        expect(m.canSilence(area({sounding: true, silenced: true, outputs: [output({acoustic: true})]}))).toBe(false);
        // the light duration runs on, but nothing is lit or sounds: "Acknowledge" alone
        expect(m.canSilence(area({lit: true}))).toBe(false);
        expect(m.canSilence(area({lit: true, outputs: [output()]}))).toBe(false);
        expect(m.canSilence(area())).toBe(false);
        expect(m.alarmRuns(area({status: 'TRIGGERED'}))).toBe(true);
        expect(m.alarmRuns(area({lit: true}))).toBe(true);
        expect(m.alarmRuns(area({sounding: true}))).toBe(true);
        expect(m.alarmRuns(area({alarm: memory}))).toBe(false);
        expect(m.openAlarms(overview([area({alarm: memory}), area(), area({alarm: memory})]))).toBe(2);
        expect(m.openAlarms(null)).toBe(0);
    });
});

describe('sensors', () => {
    it('have a kind and a state in words', () => {
        expect([...m.SENSOR_KINDS, 'x'].map((k) => m.sensorKindLabel(k, t))).toEqual(['Door', 'Window', 'Motion', 'Tamper', 'Hazard (smoke, water)', 'Panic', 'Outdoor (pre-alarm)', 'x']);
        const state = (over: Partial<SensorView>) => m.sensorState(sensor(over), t);
        expect(state({})).toEqual({text: 'closed', look: 'quiet'});
        expect(state({active: true})).toEqual({text: 'open', look: 'active'});
        expect(state({kind: 'window', active: true}).text).toBe('open');
        expect(state({kind: 'motion', active: true})).toEqual({text: 'motion', look: 'active'});
        expect(state({kind: 'motion'})).toEqual({text: 'quiet', look: 'quiet'});
        expect(state({kind: 'hazard', active: true})).toEqual({text: 'active', look: 'active'});
        expect(state({known: false})).toEqual({text: 'no value yet', look: 'unknown'});
        expect(state({unreachable: true, known: false})).toEqual({text: 'unreachable', look: 'trouble'});
        expect(state({tamper: true, unreachable: true})).toEqual({text: 'tamper', look: 'trouble'});
    });
    it('are set up by their kind', () => {
        expect(['door', 'window', 'tamper', 'motion', 'hazard', 'panic'].map(m.defaultLevels)).toEqual([['perimeter', 'full'], ['perimeter', 'full'], ['perimeter', 'full'], ['full'], [], []]);
        expect(m.alwaysKind('hazard') && m.alwaysKind('panic') && !m.alwaysKind('door')).toBe(true);
        const s = m.sensorFromProposal('HmIP-RF/A:1', 'Haustür', {datapoint: 'STATE', kind: 'window', levels: ['perimeter', 'full'], active: ['OPEN']});
        expect(s).toEqual({datapoint: 'HmIP-RF/A:1/STATE', name: 'Haustür', kind: 'window', levels: ['perimeter', 'full'], entry_delay: false, always: false, may_be_open: false, silent: false, active: ['OPEN']});
        // what a kind cannot have is taken away
        const all = {...s, entry_delay: true, always: true, may_be_open: true, silent: true};
        expect(m.fitSensor({...all, kind: 'hazard'})).toMatchObject({levels: [], entry_delay: false, always: false, may_be_open: false, silent: false});
        expect(m.fitSensor({...all, kind: 'panic'})).toMatchObject({levels: [], always: false, silent: true});
        expect(m.fitSensor({...all, kind: 'door'})).toMatchObject({levels: [], always: true, entry_delay: false, may_be_open: false, silent: false});
        expect(m.fitSensor({...all, always: false, kind: 'tamper'})).toMatchObject({levels: ['perimeter', 'full'], entry_delay: false, may_be_open: false});
        expect(m.fitSensor({...all, always: false, kind: 'door'})).toMatchObject({levels: ['perimeter', 'full'], entry_delay: true, may_be_open: true, silent: false});
        // (the sensor that was given is not changed)
        expect(all.levels).toEqual(['perimeter', 'full']);
    });
    it('name their active values in a field', () => {
        expect(m.activeText(['OPEN', 2, true])).toBe('OPEN, 2, true');
        expect(m.parseActive(' OPEN, 2 ,true,false, -1.5,, TILTED ')).toEqual(['OPEN', 2, true, false, -1.5, 'TILTED']);
        expect(m.parseActive('')).toEqual([]);
        expect(m.channelOf('HmIP-RF/A:1/STATE')).toBe('HmIP-RF/A:1');
        expect(m.channelOf('nonsense')).toBe('nonsense');
        expect([m.deviceOf('HmIP-RF/A:1/STATE'), m.deviceOf('HmIP-RF/A:3'), m.deviceOf('HmIP-RF/A')]).toEqual(['HmIP-RF/A', 'HmIP-RF/A', 'HmIP-RF/A']);
    });
});

describe('the picker', () => {
    const devices: Device[] = [
        {interface: 'HmIP-RF', address: 'A', name: 'Kontakt', type: 'HMIP-SWDO', channels: [{address: 'A:1', name: 'Haustür', type: 'SHUTTER_CONTACT', rooms: ['Flur'], sensors: [{datapoint: 'STATE', kind: 'window', levels: [], active: []}]}]},
        {interface: 'HmIP-RF', address: 'B', type: 'HmIP-ASIR', channels: [{address: 'B:3', type: 'ALARM_SWITCH_VIRTUAL_RECEIVER', output: {types: ['siren'], tones: ['DISABLE_ACOUSTIC_SIGNAL', 'FREQUENCY_RISING']}}]},
        {interface: 'BidCos-RF', address: 'C', name: 'Taster', type: 'HM-PB', channels: [{address: 'C:1', type: 'KEY', sensors: [], output: {types: [], reason: 'no-on-time'}}]},
    ];
    it('lists the channels that can be what is looked for, with their names', () => {
        expect(m.candidates(devices, 'sensor', '')).toEqual([{channel: 'HmIP-RF/A:1', name: 'Haustür', device: 'Kontakt · HMIP-SWDO', type: 'SHUTTER_CONTACT', rooms: 'Flur', sensors: devices[0]!.channels[0]!.sensors, output: null}]);
        const out = m.candidates(devices, 'output', '');
        // a channel without a name has its device's, a device without one its address
        expect(out.map((c) => [c.channel, c.name, c.device])).toEqual([['HmIP-RF/B:3', 'B:3', 'HmIP-ASIR'], ['BidCos-RF/C:1', 'Taster', 'Taster · HM-PB']]);
    });
    it('lists the keys of the virtual remotes after the real devices', () => {
        const key = (n: number) => ({address: `V:${n}`, type: 'KEY_TRANSCEIVER', sensors: [{datapoint: 'PRESS_SHORT', kind: 'panic', levels: [], active: []}]});
        const remote: Device = {interface: 'HmIP-RF', address: 'V', name: 'Virtuelle Fernbedienung', type: 'HmIP-RCV-50', channels: [key(1), key(2)]};
        const old: Device = {interface: 'BidCos-RF', address: 'W', name: 'BidCoS-RF', type: 'HM-RCV-50', channels: [key(3)]};
        expect(m.candidates([remote, old, ...devices], 'sensor', '').map((c) => c.channel)).toEqual(['HmIP-RF/A:1', 'HmIP-RF/V:1', 'HmIP-RF/V:2', 'BidCos-RF/V:3']);
        expect(m.virtualRemote(remote) && m.virtualRemote(old) && !m.virtualRemote(devices[0]!)).toBe(true);
    });
    it('searches names, types, rooms and addresses', () => {
        for (const q of ['haust', 'FLUR', 'swdo', 'shutter', ' A:1 ', 'kontakt']) expect(m.candidates(devices, 'sensor', q), q).toHaveLength(1);
        expect(m.candidates(devices, 'sensor', 'sirene')).toEqual([]);
        expect(m.candidates(devices, 'output', 'asir')).toHaveLength(1);
    });
});

describe('control devices', () => {
    const devices: Device[] = [
        {interface: 'HmIP-RF', address: '000K', name: 'Schlüsselbund', type: 'HmIP-KRCA', channels: [
            {address: '000K:1', name: 'Taste Vollschutz', type: 'KEY_TRANSCEIVER', rooms: ['Flur'], sensors: [{datapoint: 'PRESS_LONG', kind: 'panic', levels: [], active: []}], controls: [{datapoint: 'PRESS_SHORT'}]},
            {address: '000K:2', type: 'KEY_TRANSCEIVER', controls: [{datapoint: 'PRESS_SHORT'}]},
        ]},
        {interface: 'BidCos-RF', address: 'OEQ1', type: 'HM-PB-2-WM55-2', channels: [{address: 'OEQ1:1', type: 'KEY', controls: [{datapoint: 'PRESS_SHORT'}]}]},
        // a keypad: the codes' lock and unlock channels become one entry per code; a code that
        // lacks one of the two is not offered
        {interface: 'HmIP-RF', address: '000P', name: 'Keypad Haustür', type: 'HmIP-WKP', channels: [
            {address: '000P:3', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_LOCK', action: 'arm_full', code: 2}]},
            {address: '000P:4', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_UNLOCK', action: 'disarm', code: 2}]},
            {address: '000P:1', type: 'ACCESS_TRANSCEIVER', rooms: ['Eingang'], controls: [{datapoint: 'PRESS_LOCK', action: 'arm_full', code: 1}]},
            {address: '000P:2', type: 'ACCESS_TRANSCEIVER', rooms: ['Eingang'], controls: [{datapoint: 'PRESS_UNLOCK', action: 'disarm', code: 1}]},
            {address: '000P:5', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_LOCK', action: 'arm_full', code: 3}]},
            {address: '000P:8', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_UNLOCK', action: 'disarm', code: 4}]},
        ]},
        {interface: 'HmIP-RF', address: '000Q', type: 'HmIP-WKP', channels: [
            {address: '000Q:1', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_LOCK', action: 'arm_full', code: 1}]},
            {address: '000Q:2', type: 'ACCESS_TRANSCEIVER', controls: [{datapoint: 'PRESS_UNLOCK', action: 'disarm', code: 1}]},
        ]},
        {interface: 'HmIP-RF', address: '000S', name: 'Sirene', type: 'HmIP-ASIR', channels: [{address: '000S:3', type: 'ALARM_SWITCH_VIRTUAL_RECEIVER', output: {types: ['siren']}}]},
    ];
    it('are keys and a keypad\'s codes, to search and choose from', () => {
        const all = m.controlCandidates(devices, '', t);
        expect(all.map((c) => `${c.id}|${c.name}|${c.device}|${c.rooms}|${c.code}`)).toEqual([
            'HmIP-RF/000K:1/PRESS_SHORT|Taste Vollschutz|Schlüsselbund · HmIP-KRCA|Flur|0',
            'HmIP-RF/000K:2/PRESS_SHORT|Schlüsselbund|Schlüsselbund · HmIP-KRCA||0',
            'BidCos-RF/OEQ1:1/PRESS_SHORT|OEQ1:1|HM-PB-2-WM55-2||0',
            'HmIP-RF/000P:1/PRESS_LOCK|Keypad Haustür, code 1|Keypad Haustür · HmIP-WKP|Eingang|1',
            'HmIP-RF/000P:3/PRESS_LOCK|Keypad Haustür, code 2|Keypad Haustür · HmIP-WKP||2',
            'HmIP-RF/000Q:1/PRESS_LOCK|000Q, code 1|HmIP-WKP||1',
        ]);
        expect(all[3]).toMatchObject({press: '', lock: 'HmIP-RF/000P:1/PRESS_LOCK', unlock: 'HmIP-RF/000P:2/PRESS_UNLOCK'});
        expect(all[0]).toMatchObject({press: 'HmIP-RF/000K:1/PRESS_SHORT', lock: '', unlock: ''});
        expect(m.controlCandidates(devices, ' keypad ', t).map((c) => c.id)).toEqual(['HmIP-RF/000P:1/PRESS_LOCK', 'HmIP-RF/000P:3/PRESS_LOCK', 'HmIP-RF/000Q:1/PRESS_LOCK']);
        expect(m.controlCandidates(devices, 'key_transceiver', t)).toHaveLength(2);
        expect(m.controlCandidates(devices, 'flur', t)).toHaveLength(1);
        expect(m.controlCandidates(devices, 'sirene', t)).toEqual([]);
    });
    it('become entries of the area\'s file: a key one, a code its lock and its unlock', () => {
        const all = m.controlCandidates(devices, '', t);
        expect(m.controlsFromCandidate(all[0]!, ' Schlüsselbund Panik ', 'panic')).toEqual([{datapoint: 'HmIP-RF/000K:1/PRESS_SHORT', name: 'Schlüsselbund Panik', action: 'panic'}]);
        expect(m.controlsFromCandidate(all[3]!, 'Keypad Anna', 'arm_perimeter')).toEqual([
            {datapoint: 'HmIP-RF/000P:1/PRESS_LOCK', name: 'Keypad Anna', action: 'arm_perimeter'},
            {datapoint: 'HmIP-RF/000P:2/PRESS_UNLOCK', name: 'Keypad Anna', action: 'disarm'},
        ]);
        // a code's lock never does anything but arm, whatever was chosen
        expect(m.controlsFromCandidate(all[3]!, '', 'panic').map((c) => c.action)).toEqual(['arm_full', 'disarm']);
    });
    it('say what a press does and can do, and what their device reports', () => {
        expect(['arm_full', 'arm_perimeter', 'disarm', 'panic', 'x'].map((a) => m.controlActionLabel(a, t))).toEqual(['Full protection', 'Perimeter', 'Disarm', 'Panic', 'x']);
        expect(m.controlActions('HmIP-RF/000K:1/PRESS_SHORT')).toEqual(['arm_full', 'arm_perimeter', 'disarm', 'panic']);
        expect(m.controlActions('HmIP-RF/000P:1/PRESS_LOCK')).toEqual(['arm_full', 'arm_perimeter']);
        expect(m.controlActions('HmIP-RF/000P:2/PRESS_UNLOCK')).toEqual(['disarm']);
        expect(m.controlState(control(), t)).toEqual({text: 'ready', look: 'quiet'});
        expect(m.controlState(control({tamper: true}), t)).toEqual({text: 'tamper', look: 'trouble'});
        expect(m.controlState(control({unreachable: true, tamper: true}), t)).toEqual({text: 'unreachable', look: 'trouble'});
    });
    it('are never also sensors: a key is one or the other', () => {
        const haus = area({config: {...m.newArea(), key: 'haus', name: 'Haus', controls: [{datapoint: 'HmIP-RF/000K:1/PRESS_SHORT', name: '', action: 'disarm'}]}});
        const garage = area({key: 'garage', name: 'Garage', config: {...m.newArea(), key: 'garage', name: 'Garage', sensors: [{datapoint: 'HmIP-RF/000K:2/PRESS_LONG', name: '', kind: 'panic', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: []}]}});
        const areas = [haus, garage];
        expect(m.controlTaken(areas, 'haus', ['HmIP-RF/000K:1/PRESS_SHORT'], t)).toBe('is a control device of this area');
        // a control device of another area can be one here too: one key arms both
        expect(m.controlTaken(areas, 'garage', ['HmIP-RF/000K:1/PRESS_SHORT'], t)).toBe('');
        // the other press of a key that is a panic sensor - of whichever area
        expect(m.controlTaken(areas, 'haus', ['HmIP-RF/000K:2/PRESS_SHORT'], t)).toBe('is a sensor of the area Garage');
        expect(m.controlTaken(areas, 'garage', ['HmIP-RF/000P:1/PRESS_LOCK', 'HmIP-RF/000P:2/PRESS_UNLOCK'], t)).toBe('');
        expect(m.controlTaken(areas, 'nowhere', ['HmIP-RF/000K:3/PRESS_SHORT'], t)).toBe('');
        expect(m.sensorTakenByControl(areas, 'HmIP-RF/000K:1', t)).toBe('is a control device of the area Haus');
        expect(m.sensorTakenByControl(areas, 'HmIP-RF/000K:2', t)).toBe('');
    });
});

describe('outputs', () => {
    it('have a type and a state in words', () => {
        expect([...m.OUTPUT_TYPES, 'x'].map((k) => m.outputTypeLabel(k, t))).toEqual(['Siren', 'Light', 'Switch', 'MP3 player', 'x']);
        const state = (over: Partial<OutputView>) => m.outputState(output(over), t);
        expect(state({})).toEqual({text: 'off', look: 'quiet'});
        expect(state({acoustic: true, optical: true})).toEqual({text: 'sound and light', look: 'active'});
        expect(state({acoustic: true})).toEqual({text: 'sounding', look: 'active'});
        expect(state({optical: true})).toEqual({text: 'light on', look: 'active'});
        expect(state({testing: true, acoustic: true})).toEqual({text: 'test running', look: 'test'});
        expect(state({unreachable: true, testing: true})).toEqual({text: 'unreachable', look: 'trouble'});
        expect(state({failed: 'no answer', unreachable: true})).toEqual({text: 'failed', look: 'trouble'});
    });
    it('are tested only while the area is disarmed and no alarm runs', () => {
        expect(m.canTest(area())).toBe(true);
        expect(m.canTest(area({status: 'ARMED_FULL'}))).toBe(false);
        expect(m.canTest(area({lit: true}))).toBe(false);
        expect(m.canTest(area({sounding: true}))).toBe(false);
        expect(m.canTest(area({silenced: true}))).toBe(false);
    });
    it('are set up by their type', () => {
        expect(m.newOutput('HmIP-RF/B:3', 'Sirene', {types: ['siren']})).toEqual({channel: 'HmIP-RF/B:3', name: 'Sirene', type: 'siren', on: ['intrusion', 'tamper', 'panic', 'hazard'], not_when_silent: false, confirm: false, prealarm: false, values: {}});
        expect(m.newOutput('x', '', {types: ['light', 'switch']}).type).toBe('light');
        expect(m.newOutput('x', '', {types: []}).type).toBe('switch');
        const all = {...m.newOutput('x', '', {types: ['siren']}), confirm: true, not_when_silent: true, values: {ACOUSTIC_ALARM_SELECTION: 'A', OPTICAL_ALARM_SELECTION: 'B', LEVEL: 0.5}};
        expect(m.fitOutput(all)).toMatchObject({confirm: true, not_when_silent: true, values: {ACOUSTIC_ALARM_SELECTION: 'A', OPTICAL_ALARM_SELECTION: 'B'}});
        expect(m.fitOutput(all).values.LEVEL).toBeUndefined();
        expect(m.fitOutput({...all, type: 'light'})).toMatchObject({confirm: false, not_when_silent: true, values: {LEVEL: 0.5}});
        expect(Object.keys(m.fitOutput({...all, type: 'light'}).values)).toEqual(['LEVEL']);
        expect(m.fitOutput({...all, type: 'switch'})).toMatchObject({confirm: false, not_when_silent: false});
        expect(Object.keys(all.values)).toHaveLength(3);
        expect(m.choices(['DISABLE_ACOUSTIC_SIGNAL', 'FREQUENCY_RISING', 'FREQUENCY_FALLING'])).toEqual(['FREQUENCY_RISING', 'FREQUENCY_FALLING']);
        expect(m.choices(undefined)).toEqual([]);
        expect(m.entryLabel('BLINKING_ALTERNATELY_REPEATING')).toBe('Blinking alternately repeating');
    });
});

describe('an area\'s settings', () => {
    it('start with the defaults', () => {
        expect(m.newArea()).toMatchObject({name: '', exit_delay: {perimeter: 0, full: 30}, entry_delay: 30, alarm_duration: 180, light_duration: 3600, alarms_per_arming: 3, silent: false, sensors: [], outputs: []});
        const a = m.newArea();
        const b = m.cloneArea(a);
        b.exit_delay.full = 5;
        b.sensors.push(m.sensorFromProposal('x', '', {datapoint: 'STATE', kind: 'door', levels: [], active: []}));
        expect([a.exit_delay.full, a.sensors.length]).toEqual([30, 0]);
    });
    it('are held to the model\'s limits, each field by itself', () => {
        const check = (over: Partial<AreaConfig>, others: string[] = []) => m.checkArea({...m.newArea(), name: 'Haus', ...over}, others, t);
        expect(check({})).toEqual({});
        expect(check({name: '  '})).toEqual({name: 'A name is needed.'});
        expect(check({name: 'x'.repeat(81)})).toEqual({name: 'At most 80 characters.'});
        expect(check({name: 'ü'.repeat(80)})).toEqual({});
        expect(check({name: ' haus '}, ['Garage', 'HAUS'])).toEqual({name: 'An area with this name exists.'});
        expect(check({exit_delay: {perimeter: -1, full: 301}})).toEqual({exit_perimeter: 'A whole number from 0 to 300.', exit_full: 'A whole number from 0 to 300.'});
        expect(check({entry_delay: 1.5})).toEqual({entry_delay: 'A whole number from 0 to 300.'});
        expect(check({entry_delay: null as unknown as number})).toEqual({entry_delay: 'A whole number from 0 to 300.'});
        expect(check({alarm_duration: 19})).toEqual({alarm_duration: 'A whole number from 20 to 600.'});
        expect(check({alarm_duration: 601}).alarm_duration).toBe('A whole number from 20 to 600.');
        expect(check({light_duration: 30})).toEqual({light_duration: 'A whole number from 1 to 60.'});
        expect(check({light_duration: 3660})).toEqual({light_duration: 'A whole number from 1 to 60.'});
        expect(check({alarm_duration: 600, light_duration: 300})).toEqual({light_duration: 'Not shorter than the alarm duration.'});
        expect(check({alarms_per_arming: 0})).toEqual({alarms_per_arming: 'A whole number from 1 to 10.'});
        expect(check({alarms_per_arming: 11})).toEqual({alarms_per_arming: 'A whole number from 1 to 10.'});
    });
    it('shows the area the address names, else the first', () => {
        const areas = [area({key: 'garage'}), area({key: 'haus'})];
        expect(m.pickArea(areas, 'haus')!.key).toBe('haus');
        expect(m.pickArea(areas, 'nowhere')!.key).toBe('garage');
        expect(m.pickArea(areas, '')!.key).toBe('garage');
        expect(m.pickArea([], 'haus')).toBeNull();
    });
});

describe('warnings', () => {
    it('name what is not in order, the gravest first, each device once', () => {
        const haus = area({
            state_lost: true, unsaved: 'state: disk full', interfaces_down: ['BidCos-RF'],
            sensors: [
                sensor({low_battery: true}),
                sensor({datapoint: 'HmIP-RF/A:1/SABOTAGE', label: 'Haustür Sabotage', low_battery: true, tamper: true}),
                sensor({datapoint: 'HmIP-RF/M:1/MOTION', label: 'Flur', unreachable: true, known: false}),
                sensor({datapoint: 'BidCos-RF/K:1/STATE', label: 'Keller', known: false}),
            ],
            outputs: [output({failed: 'no answer', unreachable: true}), output({channel: 'HmIP-RF/L:4', label: 'Licht', unreachable: true, low_battery: true})],
            // the control devices: a key fob with two keys (one device), a keypad whose tamper contact is open
            controls: [
                control({low_battery: true, unreachable: true}),
                control({datapoint: 'HmIP-RF/K:2/PRESS_SHORT', label: 'Schlüsselbund Unscharf', low_battery: true, unreachable: true}),
                control({datapoint: 'HmIP-RF/P:1/PRESS_LOCK', label: 'Keypad', tamper: true}),
                control({datapoint: 'HmIP-RF/M:4/PRESS_SHORT', label: 'Taste am Melder', unreachable: true, tamper: false}),
            ],
        });
        const garage = area({key: 'garage', name: 'Garage', sensors: [sensor({datapoint: 'HmIP-RF/G:1/STATE', label: 'Tor', known: false}), sensor({datapoint: 'HmIP-RF/M:1/MOTION', label: 'Flur', unreachable: true})]});
        const list = m.warnings(overview([haus, garage], {bad_files: [{path: 'areas/x.yaml', error: 'line 3'}]}), t);
        expect(list.map((w) => `${w.kind}|${w.area}|${w.text}`)).toEqual([
            'file||The file areas/x.yaml is not used: line 3',
            'state|Haus|The state that was kept could not be read: the area started disarmed.',
            'state|Haus|The state could not be written: state: disk full',
            'interface|Haus|The interface BidCos-RF is not connected: its sensors are not watched.',
            'output|Haus|Sirene: the last command failed (no answer)',
            'unreachable|Haus|Licht is unreachable',
            'tamper|Haus|Haustür Sabotage: tamper contact open',
            'unreachable|Haus|Flur is unreachable',
            'unreachable|Haus|Schlüsselbund is unreachable',
            'tamper|Haus|Keypad: tamper contact open',
            // (a sensor of an interface that is down is not named again; one of another area is)
            'unknown|Garage|Tor: no value yet',
            'battery|Haus|Haustür: battery low',
            'battery|Haus|Licht: battery low',
            'battery|Haus|Schlüsselbund: battery low',
        ]);
        expect(m.warnings(overview([area({sensors: [sensor()], outputs: [output()], controls: [control()]})]), t)).toEqual([]);
    });
});

describe('the log', () => {
    const entry = (event: string, over: Partial<LogEntry> = {}): LogEntry => ({area: 'haus', area_name: 'Haus', seq: 1, time: '2026-11-28T20:00:00Z', event, status: 'DISARMED', ...over});
    it('says every event in words', () => {
        const text = (event: string, over: Partial<LogEntry> = {}) => m.logText(entry(event, {sensors: ['Haustür', 'Flur'], kind: 'intrusion', detail: 'why', ...over}), t);
        expect(text('exit_delay')).toBe('Exit delay started');
        expect(text('armed', {status: 'ARMED_FULL'})).toBe('Armed: Full protection');
        expect(text('armed', {status: 'ARMED_PERIMETER'})).toBe('Armed: Perimeter');
        expect(text('armed', {status: 'TRIGGERED'})).toBe('Armed');
        expect(text('disarmed')).toBe('Disarmed');
        expect(text('refused')).toBe('Refused: why');
        expect(text('refused', {detail: undefined})).toBe('Refused: ');
        // the engine's reasons, in the page's words
        expect(text('refused', {detail: 'arm full: not ready'})).toBe('Full protection refused - not ready: Haustür, Flur');
        expect(text('refused', {detail: 'arm perimeter: armed at the other level'})).toBe('Perimeter refused: armed at the other level');
        expect(text('refused', {detail: 'arm full: something new'})).toBe('Refused: arm full: something new');
        expect(text('refused', {detail: 'arm full: not allowed for this source'})).toBe('Full protection refused: not allowed for this source');
        expect(text('refused', {detail: 'arm perimeter: not allowed for this source'})).toBe('Perimeter refused: not allowed for this source');
        expect(text('refused', {detail: 'disarm: not allowed for this source'})).toBe('Disarming refused: not allowed for this source');
        // a refusal that came again and again: how often, in how long
        expect(text('refused', {detail: 'disarm: not allowed for this source', repeated: 120, since: '2026-11-28T19:50:05Z'})).toBe('Disarming refused: not allowed for this source (repeated 120 times in 9 min 55 s)');
        expect(text('refused', {detail: 'why', repeated: 1})).toBe('Refused: why (repeated once in 1 s)');
        expect(text('refused', {detail: 'why', repeated: 2, since: 'not a time'})).toBe('Refused: why (repeated 2 times in 1 s)');
        expect(text('refused', {detail: 'silence: not allowed for this source'})).toBe('Silencing refused: not allowed for this source');
        expect(text('refused', {detail: 'acknowledge: not allowed for this source'})).toBe('Acknowledging refused: not allowed for this source');
        expect(text('refused', {detail: 'test: not allowed for this source', sensors: ['Sirene']})).toBe('Test refused - not allowed for this source: Sirene');
        expect(text('refused', {detail: 'test: only while disarmed and no alarm is running', sensors: ['Sirene']})).toBe('Test refused - only while disarmed and no alarm is running: Sirene');
        // the rules for the addon that sends messages: one datapoint of the area's device each
        const rules = m.notifyRules(t);
        expect(rules.map((r) => r.id)).toEqual(['alarm', 'panic', 'tamper', 'full', 'perimeter', 'disarmed', 'not-ready', 'prealarm']);
        expect(rules.at(-1)).toMatchObject({datapoint: 'PREALARM', op: 'true', condition: 'is true', resolved: true, urgent: false});
        // an alarm says its kind in the page's words and the sensor, and is sent in the quiet hours too
        expect(rules[0]).toMatchObject({datapoint: 'ALARM', op: 'true', priority: 'high', resolved: true, urgent: true, label: '{ALARM_KIND|NONE=Alarm|0=Alarm|INTRUSION=Intrusion|1=Intrusion|TAMPER=Tamper|2=Tamper|PANIC=Panic|3=Panic|HAZARD=Hazard|4=Hazard}: {ALARM_SENSOR|=no sensor named}'});
        expect(rules.find((r) => r.id === 'full')).toMatchObject({datapoint: 'STATE', op: 'eq', value: 'ARMED_FULL', condition: 'is equal to ARMED_FULL', resolved: false});
        expect(rules.find((r) => r.id === 'not-ready')).toMatchObject({datapoint: 'READY', op: 'false', for_s: 600, condition: 'is false for 10 min', label: 'Not ready: {OPEN_SENSORS} sensors open'});
        expect(m.areaDevice('haus')).toBe('area-haus:1');
        // a word of the page never breaks a placeholder: no bar, brace or equals sign in it
        for (const r of rules) for (const ph of r.label.match(/\{[^}]*\}/g) ?? []) expect(ph, r.id).toMatch(/^\{[A-Z_]+(\|[^|{}=]*=[^|{}=]*)*\}$/);
        // and it fits what Notify takes as a rule's text
        for (const r of rules) expect(r.label.length, r.id).toBeLessThanOrEqual(300);
        // the link Notify's form takes: the datapoint, the condition, the text, the name, the delivery
        const haus = {key: 'haus', name: 'Haus'};
        const q = new URLSearchParams(m.notifyQuery(rules[0]!, haus));
        expect(Object.fromEntries(q)).toEqual({interface: 'Alarm', address: 'area-haus:1', key: 'ALARM', op: 'true', label: rules[0]!.label, link: '/nav/alarm/', name: 'Haus: Alarm', priority: 'high', resolved: '1', every_time: '1', ignore_quiet: '1'});
        const full = new URLSearchParams(m.notifyQuery(rules.find((r) => r.id === 'full')!, haus));
        expect(Object.fromEntries(full)).toEqual({interface: 'Alarm', address: 'area-haus:1', key: 'STATE', op: 'eq', value: 'ARMED_FULL', label: 'Armed: full protection', link: '/nav/alarm/', name: 'Haus: Full protection', priority: 'normal', resolved: '0', every_time: '1'});
        expect(new URLSearchParams(m.notifyQuery(rules.find((r) => r.id === 'not-ready')!, haus)).get('for_s')).toBe('600');
        expect(new URLSearchParams(m.notifyQuery(rules[0]!, {key: 'x', name: 'N'.repeat(80)})).get('name')).toHaveLength(64);
        expect(m.notifyLink(rules[0]!, haus)).toBe('/addons/notify/#rule-new?' + q.toString());
        // which Notify takes a rule from a link
        expect(m.notifySupports('0.2.0')).toBe(true);
        expect(m.notifySupports('0.2.1')).toBe(true);
        expect(m.notifySupports('1.0.0-beta.1')).toBe(true);
        expect(m.notifySupports('0.10.0')).toBe(true);
        expect(m.notifySupports('0.1.0')).toBe(false);
        expect(m.notifySupports('0.1.9')).toBe(false);
        expect(m.notifySupports('0.0.0-lab.867249d')).toBe(true);
        expect(m.notifySupports('dev')).toBeUndefined();
        expect(m.notifySupports(undefined)).toBeUndefined();
        // the hand-over: inside the system's shell the rule goes into the session storage and
        // the shell shows Notify; on the page by itself, or in a frame of another site, the link
        const store = new Map<string, string>();
        const storage = {setItem: (k: string, v: string) => void store.set(k, v)} as unknown as Storage;
        const here = {origin: 'https://ccu'} as Location;
        let went = '';
        const shell = {location: {origin: 'https://ccu', assign: (u: string) => void (went = u)}} as unknown as Window;
        const framed = {top: shell, self: {} as Window & typeof globalThis, sessionStorage: storage, location: here};
        expect(m.handOver('a=1', framed)).toBe(true);
        expect(store.get('notify.rule-new')).toBe('?a=1');
        expect(went).toBe('/nav/notify/');
        const alone = {} as Window & typeof globalThis;
        expect(m.handOver('a=1', {top: alone, self: alone, sessionStorage: storage, location: here})).toBe(false);
        expect(m.handOver('a=1', {top: null as unknown as Window, self: alone, sessionStorage: storage, location: here})).toBe(false);
        const foreign = {location: {origin: 'https://ha.example', assign: () => void (went = 'foreign')}} as unknown as Window;
        expect(m.handOver('a=1', {top: foreign, self: alone, sessionStorage: storage, location: here})).toBe(false);
        const closed = {get location(): Location { throw new Error('cross-origin'); }} as unknown as Window;
        expect(m.handOver('a=1', {top: closed, self: alone, sessionStorage: storage, location: here})).toBe(false);
        expect(went).toBe('/nav/notify/');
        // the switches of a sensor and of an output, as the lists name them
        expect(m.sensorOptions({datapoint: 'a/b:1/C', name: '', kind: 'door', levels: [], entry_delay: true, always: true, may_be_open: true, silent: true, active: []}, t)).toEqual(['entry delay', 'always active', 'may be open', 'silent']);
        expect(m.sensorOptions({datapoint: 'a/b:1/C', name: '', kind: 'door', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: []}, t)).toEqual([]);
        expect(m.sensorOptions(undefined, t)).toEqual([]);
        expect(m.outputOptions({channel: 'a/b:1', name: '', type: 'siren', on: [], not_when_silent: true, confirm: true, prealarm: true, values: {}}, t)).toEqual(['at a pre-alarm', 'confirmation tones', 'not at a silent alarm']);
        expect(m.outputOptions({channel: 'a/b:1', name: '', type: 'siren', on: [], not_when_silent: false, confirm: false, prealarm: false, values: {}}, t)).toEqual([]);
        expect(m.outputOptions(undefined, t)).toEqual([]);
        // a datapoint typed by hand: a key is a panic key, the rest a window at both levels
        expect(m.sensorByHand('BidCos-RF/BidCoS-RF:1/PRESS_SHORT')).toMatchObject({kind: 'panic', levels: [], always: false});
        expect(m.sensorByHand('HmIP-RF/000A:1/PRESS_LONG').kind).toBe('panic');
        expect(m.sensorByHand('HmIP-RF/000A:1/STATE')).toMatchObject({kind: 'window', levels: ['perimeter', 'full'], name: ''});
        expect(text('bypassed')).toBe('Armed anyway - bypassed: Haustür, Flur');
        expect(text('waiting')).toBe('Not in order at arming, watched once it is: Haustür, Flur');
        expect(text('watched')).toBe('Watched again: Haustür, Flur');
        expect(text('entry_delay')).toBe('Entry delay started: Haustür, Flur');
        expect(text('alarm')).toBe('Alarm (Intrusion): Haustür, Flur');
        expect(text('alarm', {kind: undefined, sensors: undefined})).toBe('Alarm (): ');
        expect(text('alarm_more', {kind: 'hazard'})).toBe('Further activation (Hazard): Haustür, Flur');
        expect(text('alarm_more', {kind: undefined})).toBe('Further activation (): Haustür, Flur');
        expect(text('alarm_not_sounded')).toBe('Activation without a new signal (Intrusion): Haustür, Flur');
        expect(text('alarm_not_sounded', {kind: undefined})).toBe('Activation without a new signal (): Haustür, Flur');
        expect(text('alarm_duration_over')).toBe('The alarm duration is over');
        expect(text('light_duration_over')).toBe('The light duration is over');
        expect(text('silenced')).toBe('Siren silenced');
        expect(text('acknowledged')).toBe('Alarm acknowledged');
        expect(text('tamper')).toBe('Tamper contact open: Haustür, Flur');
        expect(text('tamper_end')).toBe('Tamper contact closed: Haustür, Flur');
        expect(text('unreachable')).toBe('Unreachable: Haustür, Flur');
        expect(text('reachable')).toBe('Reachable again: Haustür, Flur');
        expect(text('low_battery')).toBe('Battery low: Haustür, Flur');
        expect(text('battery_ok')).toBe('Battery in order again: Haustür, Flur');
        expect(text('interface_down', {sensors: ['HmIP-RF']})).toBe('Interface not connected: HmIP-RF');
        expect(text('interface_up', {sensors: ['HmIP-RF']})).toBe('Interface connected again: HmIP-RF');
        expect(text('output_failed', {sensors: ['Sirene']})).toBe('Output failed: Sirene (why)');
        expect(text('output_failed', {sensors: ['Sirene'], detail: undefined})).toBe('Output failed: Sirene ()');
        expect(text('output_ok', {sensors: ['Sirene']})).toBe('Output answers again: Sirene');
        expect(text('output_test', {sensors: ['Sirene']})).toBe('Output tested: Sirene');
        expect(text('resumed')).toBe('The service started');
        expect(text('state_lost')).toBe('The state that was kept could not be read');
        expect(text('config_changed')).toBe('The settings were changed');
        expect(text('something_new')).toBe('something_new');
    });
    it('sorts events into what they are about', () => {
        expect(['alarm', 'silenced', 'entry_delay', 'armed', 'bypassed', 'refused', 'low_battery', 'output_failed', 'interface_down', 'config_changed', 'output_test', 'something_new'].map(m.logCategory)).toEqual([
            'alarm', 'alarm', 'alarm', 'arming', 'arming', 'arming', 'trouble', 'trouble', 'trouble', 'settings', 'settings', 'trouble',
        ]);
        const list = [entry('alarm'), entry('armed'), entry('low_battery')];
        expect(m.filterLog(list, 'alarm')).toEqual([list[0]]);
        expect(m.filterLog(list, '')).toBe(list);
    });
    it('names who gave a command', () => {
        expect(['user:anna', 'user', 'device:Schlüsselbund', 'device', 'rpc:hm2mqtt', 'rpc', 'other:x', '', undefined].map((s) => m.sourceLabel(s, t))).toEqual([
            'anna', 'a person on the page', 'control device Schlüsselbund', 'a control device', 'interface client hm2mqtt', 'an interface client', 'other:x', '', '',
        ]);
    });
    it('exports as CSV, with cells a spreadsheet takes as text', () => {
        const csv = m.logCsv([entry('alarm', {kind: 'intrusion', sensors: ['Haustür', 'Flur'], status: 'TRIGGERED', source: 'user:anna'}), entry('armed', {area_name: '=SUM(A1)', status: 'ARMED_FULL', source: 'device:"x"'})], t);
        expect(csv.split('\r\n')).toEqual([
            'Time,Area,Event,By,State',
            '2026-11-28T20:00:00Z,Haus,"Alarm (Intrusion): Haustür, Flur",anna,Alarm',
            '2026-11-28T20:00:00Z,\'=SUM(A1),Armed: Full protection,"control device ""x""",Full protection',
            '',
        ]);
    });
});

describe('refusals', () => {
    it('are said in the page\'s words where the page knows the code', () => {
        expect(['already-armed', 'not-disarmed', 'forbidden', 'session-invalid', 'name-taken', 'system-unreachable', 'not-found'].map((c) => m.errorText(c, 'x', t))).toEqual([
            'The area is armed at the other level: disarm first.',
            'Only while the area is disarmed and no alarm is running.',
            'This login may not do that.',
            'The login has expired: log in to the system again.',
            'An area with this name exists.',
            'The system does not answer: the devices could not be checked. Nothing was saved.',
            'This is not there any more.',
        ]);
        expect(m.errorText('invalid', 'alarm_duration must be from 20s to 10min', t)).toBe('alarm_duration must be from 20s to 10min');
    });
    it('are said at the sensor, the output or the control device they are about', () => {
        const result = {error: 'x', problems: [{sensor: 'HmIP-RF/A:1/STATE', error: 'no such value'}, {output: 'HmIP-RF/B:3', error: 'no on-time'}, {control: 'HmIP-RF/K:1/PRESS_LONG', error: 'not a press a control device takes'}]};
        expect(m.problemAt(result, 'HmIP-RF/K:1/PRESS_LONG')).toBe('not a press a control device takes');
        expect(m.problemAt(result, 'HmIP-RF/A:1/STATE')).toBe('no such value');
        expect(m.problemAt(result, 'HmIP-RF/B:3')).toBe('no on-time');
        expect(m.problemAt(result, 'HmIP-RF/C:1')).toBe('');
        expect(m.problemAt({error: 'x'}, 'HmIP-RF/C:1')).toBe('');
        expect(m.problemAt(null, 'HmIP-RF/C:1')).toBe('');
    });
});

describe('the pre-alarm', () => {
    it('says its log events in words', () => {
        const text = (event: string, over: Partial<LogEntry> = {}) => m.logText({area: 'haus', area_name: 'Haus', seq: 1, time: '2026-11-29T20:00:00Z', event, status: 'ARMED_FULL', sensors: ['Kamera Einfahrt'], ...over}, t);
        expect(text('prealarm')).toBe('Pre-alarm: Kamera Einfahrt');
        expect(text('prealarm_over')).toBe('The pre-alarm is over');
        expect(text('prealarm_escalated', {detail: 'a second outdoor sensor within 2min'})).toBe('The pre-alarm becomes an alarm: Kamera Einfahrt (a second outdoor sensor within 2min)');
        expect(text('prealarm_escalated', {detail: 'active for 3min'})).toBe('The pre-alarm becomes an alarm: Kamera Einfahrt (active for 3min)');
        expect(text('prealarm_escalated', {detail: 'something new'})).toBe('The pre-alarm becomes an alarm: Kamera Einfahrt (something new)');
        expect(text('prealarm_escalated', {detail: undefined})).toBe('The pre-alarm becomes an alarm: Kamera Einfahrt ()');
        expect(['prealarm', 'prealarm_over', 'prealarm_escalated'].map(m.logCategory)).toEqual(['alarm', 'alarm', 'alarm']);
    });
    it('has its settings checked', () => {
        const check = (pre: Partial<AreaConfig['prealarm']>, over: Partial<AreaConfig> = {}) => m.checkArea({...m.newArea(), name: 'Haus', ...over, prealarm: {...m.newPrealarm(), ...pre}}, [], t);
        expect(check({})).toEqual({});
        expect(m.newArea().prealarm).toEqual({duration: 300, cooldown: 300, escalate: false, window: 120, sustain: 180});
        expect(Object.keys(check({duration: 9, cooldown: 3601, window: 601, sustain: 29}))).toEqual(['pre_duration', 'pre_cooldown', 'pre_window', 'pre_sustain']);
        expect(check({sustain: 0})).toEqual({});
        expect(check({sustain: 1801}).pre_sustain).toBe('0 (never), or a whole number from 30 to 1800.');
        // a switch or a player sounds at most for the alarm duration, at a pre-alarm too
        const player = {...m.newOutput('HmIP-RF/P:2', '', {types: ['player']}), prealarm: true};
        expect(check({duration: 300}, {alarm_duration: 180, outputs: [player]}).pre_duration).toBe('Not longer than the alarm duration while a switch or an MP3 player is on at a pre-alarm.');
        expect(check({duration: 180}, {alarm_duration: 180, outputs: [player]})).toEqual({});
        expect(check({duration: 300}, {alarm_duration: 180, outputs: [{...player, prealarm: false}]})).toEqual({});
    });
});

describe('outdoor and webhook sensors', () => {
    const base = {name: '', levels: ['full'], entry_delay: true, always: true, may_be_open: true, silent: true, active: [1]};
    it('have no levels and no switches outdoors', () => {
        expect(m.levelless('outdoor')).toBe(true);
        expect(m.levelless('door')).toBe(false);
        expect(m.defaultLevels('outdoor')).toEqual([]);
        expect(m.fitSensor({...base, datapoint: 'HmIP-RF/G:1/MOTION', kind: 'outdoor'})).toMatchObject({levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: [1]});
        expect(m.sensorState(sensor({kind: 'outdoor', active: true}), t)).toEqual({text: 'motion', look: 'active'});
        // a device's sensor has no token
        expect(m.fitSensor({...base, datapoint: 'HmIP-RF/G:1/MOTION', kind: 'door', token: 'x', allow: ['1.2.3.4']})).not.toHaveProperty('token');
    });
    it('are cameras with a token', () => {
        expect(m.isWebhook('Webhook/kamera:1/MOTION')).toBe(true);
        expect(m.isWebhook('HmIP-RF/A:1/STATE')).toBe(false);
        const token = m.newToken();
        expect(token).toMatch(/^[A-Za-z0-9_-]{40}$/);
        expect(m.newToken((a) => a.fill(255))).toBe('_'.repeat(40));
        expect(m.webhookId('Kamera Einfahrt', [])).toBe('kamera-einfahrt');
        expect(m.webhookId('Garten Süd/Ost', [])).toBe('garten-sued-ost');
        expect(m.webhookId('Größe ÄÖ', [])).toBe('groesse-aeoe');
        expect(m.webhookId('', [])).toBe('kamera');
        expect(m.webhookId('Kamera', ['kamera', 'kamera-2'])).toBe('kamera-3');
        const s = m.webhookSensor('Kamera', ['Webhook/kamera:1/MOTION', 'HmIP-RF/A:1/STATE'], token);
        expect(s).toEqual({datapoint: 'Webhook/kamera-2:1/MOTION', name: 'Kamera', kind: 'outdoor', levels: [], entry_delay: false, always: false, may_be_open: false, silent: false, active: [], token, allow: []});
        // a webhook sensor is always outdoors and has no values
        expect(m.fitSensor({...s, kind: 'door', active: [1], allow: ['10.0.0.1']})).toMatchObject({kind: 'outdoor', active: [], token, allow: ['10.0.0.1']});
        expect(m.hookUrl('https://ccu', '/hooks/alarm/', token)).toBe('https://ccu/hooks/alarm/' + token);
        expect(m.hookUrl('https://ccu', undefined, token)).toBe('');
        expect(m.hookUrl('https://ccu', '/hooks/alarm/', undefined)).toBe('');
    });
    it('read their list of addresses', () => {
        expect(m.parseAllow(' 192.168.1.20,\n192.168.30.0/24  fd00::/8\n')).toEqual(['192.168.1.20', '192.168.30.0/24', 'fd00::/8']);
        expect(m.parseAllow('')).toEqual([]);
        for (const ok of ['192.168.1.20', '10.0.0.0/8', '0.0.0.0/0', '2001:db8::7', 'fd00::/8', '::1']) expect(m.allowEntryOk(ok), ok).toBe(true);
        for (const bad of ['camera', '192.168.1', '192.168.1.256', '10.0.0.0/33', 'fd00::/129', '']) expect(m.allowEntryOk(bad), bad).toBe(false);
    });
});

describe('the MP3 player', () => {
    it('is an output of its own', () => {
        expect(m.acousticType('player')).toBe(true);
        expect(m.acousticType('switch')).toBe(true);
        expect(m.acousticType('light')).toBe(false);
        expect(m.newOutput('HmIP-RF/P:2', 'Ansage', {types: ['player'], sounds: 256})).toEqual({channel: 'HmIP-RF/P:2', name: 'Ansage', type: 'player', on: ['intrusion', 'panic'], not_when_silent: false, confirm: false, prealarm: false, values: {}});
        const all = {...m.newOutput('x', '', {types: ['siren']}), confirm: true, not_when_silent: true, values: {ACOUSTIC_ALARM_SELECTION: 'A', SOUNDFILE: 3, LEVEL: 0.6, DURATION_VALUE: 20}};
        expect(m.fitOutput({...all, type: 'player'})).toMatchObject({confirm: false, not_when_silent: false, values: {SOUNDFILE: 3, LEVEL: 0.6, DURATION_VALUE: 20}});
        expect(Object.keys(m.fitOutput({...all, type: 'player'}).values).sort()).toEqual(['DURATION_VALUE', 'LEVEL', 'SOUNDFILE']);
        expect(Object.keys(m.fitOutput({...all, type: 'light'}).values)).toEqual(['LEVEL']);
        expect(m.MAX_SOUND).toBe(253);
    });
});
