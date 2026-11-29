# Das Dateiformat

Ein Bereich der Alarmanlage ist eine Datei, `areas/<key>.yaml`, im Datenverzeichnis des Addons
(`/usr/local/etc/config/addons/alarm/tree/`). Die Dateien sind die Wahrheit: Die Seite schreibt sie,
und eine von Hand geänderte Datei wird beim nächsten Start gelesen. Das Verzeichnis ist ein
Git-Arbeitsverzeichnis, jede Änderung hat also einen Verlauf. Ein System hat höchstens 8 Bereiche.

Was ein Bereich gerade tut (scharf oder unscharf, eine laufende Verzögerung, ein Alarm), steht
**nicht** in dieser Datei; es wird daneben gehalten, siehe
[Der Zustandsautomat](zustandsautomat.md#was-gehalten-wird).

## Ein Beispiel

```yaml
name: Haus
exit_delay:
  perimeter: 0s
  full: 30s
entry_delay: 30s
alarm_duration: 3min
light_duration: 1h
alarms_per_arming: 3
silent: false
unreachable_is_alarm: false
rpc_may_arm: false
controls_may_bypass: false
prealarm:
  duration: 5min
  cooldown: 5min
  escalate: false
  window: 2min
  sustain: 3min
sensors:
  - datapoint: HmIP-RF/0000DA498D1234:1/STATE
    name: Haustür
    kind: door
    levels:
      - perimeter
      - full
    entry_delay: true
  - datapoint: HmIP-RF/000BD569A41234:1/MOTION
    name: Bewegung Flur
    kind: motion
    levels:
      - full
  - datapoint: HmIP-RF/00109A498F1234:1/STATE
    name: Fenstergriff Bad
    kind: window
    levels:
      - perimeter
      - full
    may_be_open: true
    active:
      - 2
      - OPEN
  - datapoint: HmIP-RF/000A1BE9A71234:1/SMOKE_DETECTOR_ALARM_STATUS
    name: Rauchmelder Flur
    kind: hazard
    active:
      - 1
      - 3
  - datapoint: HmIP-RF/0002DA498C1234:1/PRESS_LONG
    kind: panic
    silent: true
  - datapoint: BidCos-RF/OEQ1234567:1/STATE
    name: Tresor
    kind: door
    always: true
  - datapoint: HmIP-RF/00091F29A51234:1/MOTION
    name: Bewegung Garten
    kind: outdoor
  - datapoint: Webhook/kamera-einfahrt:1/MOTION
    name: Kamera Einfahrt
    kind: outdoor
    token: kV3pXw9Tz1LqR7mYc2Nf8BhJ4sGd6AeU0oKiPx5W
    allow:
      - 192.168.1.20
      - 192.168.30.0/24
outputs:
  - channel: HmIP-RF/00245A498E1234:3
    name: Sirene Flur
    type: siren
    on:
      - intrusion
      - tamper
      - panic
      - hazard
    confirm: true
    values:
      ACOUSTIC_ALARM_SELECTION: FREQUENCY_RISING
      OPTICAL_ALARM_SELECTION: BLINKING_ALTERNATELY_REPEATING
  - channel: HmIP-RF/0001D3C99C1234:4
    name: Licht Flur
    type: light
    on:
      - intrusion
      - panic
    not_when_silent: true
    prealarm: true
  - channel: BidCos-RF/OEQ7654321:1
    type: switch
    on:
      - intrusion
  - channel: HmIP-RF/0039DD898C1234:2
    name: Ansage Flur
    type: player
    on:
      - intrusion
      - panic
    values:
      DURATION_VALUE: 30
      LEVEL: 0.6
      SOUNDFILE: 3
controls:
  - datapoint: HmIP-RF/000B5D898B1234:1/PRESS_SHORT
    name: Schlüsselbund Vollschutz
    action: arm_full
  - datapoint: HmIP-RF/000B5D898B1234:2/PRESS_SHORT
    name: Schlüsselbund Hüllschutz
    action: arm_perimeter
  - datapoint: HmIP-RF/000B5D898B1234:3/PRESS_SHORT
    name: Schlüsselbund Unscharf
    action: disarm
  - datapoint: BidCos-RF/OEQ2345678:4/PRESS_SHORT
    action: panic
  - datapoint: HmIP-RF/0034DD898A1234:1/PRESS_LOCK
    name: Keypad Code 1
    action: arm_full
  - datapoint: HmIP-RF/0034DD898A1234:2/PRESS_UNLOCK
    name: Keypad Code 1
    action: disarm
```

## Der Bereich

Der Schlüssel ist der Dateiname ohne `.yaml`: Kleinbuchstaben, Ziffern und Bindestriche, höchstens 48
Zeichen. Er ändert sich nie; der Name darf sich ändern.

| Schlüssel | Bedeutung | Werte | Standard |
| --- | --- | --- | --- |
| `name` | der Name des Bereichs | 1 bis 80 Zeichen | nötig |
| `exit_delay.perimeter` | Ausgangsverzögerung beim Scharfschalten im Hüllschutz | `0s` bis `5min` | `0s` |
| `exit_delay.full` | Ausgangsverzögerung beim Scharfschalten im Vollschutz | `0s` bis `5min` | `30s` |
| `entry_delay` | Eingangsverzögerung | `0s` bis `5min` | `30s` |
| `alarm_duration` | Alarmdauer: wie lange die akustischen Signalgeber tönen | `20s` bis `10min` | `3min` |
| `light_duration` | wie lange die optischen Signalgeber an bleiben, wenn niemand unscharf schaltet | `1min` bis `1h`, nicht kürzer als `alarm_duration` | `1h` |
| `alarms_per_arming` | wie oft die Signalgeber starten, je Alarmart, zwischen einem Scharfschalten und dem Unscharfschalten oder dem Bestätigen | 1 bis 10 | 3 |
| `silent` | Stiller Alarm: Einbruch, Sabotage und Panik tönen nicht (Rauch und Wasser tönen immer) | `true`, `false` | `false` |
| `unreachable_is_alarm` | ein Melder, der im scharfen Bereich nicht mehr erreichbar ist, ist ein Sabotagealarm und nicht nur eine Warnung | `true`, `false` | `false` |
| `rpc_may_arm` | Clients der lite-rpc-Schnittstelle dürfen scharf und unscharf schalten, stummschalten und bestätigen; ohne ihn sehen sie den Bereich und können einen Panikalarm auslösen, mehr nicht | `true`, `false` | `false` |
| `controls_may_bypass` | ein Bedienteil darf trotz offener Melder scharf schalten (sie werden ausgeblendet und im Protokoll genannt) | `true`, `false` | `false` |
| `prealarm.duration` | wie lange die Signalgeber mit `prealarm` bei einem Voralarm an sind; nie länger als `light_duration`, und nicht länger als `alarm_duration`, solange ein Schalter oder Player eingetragen ist | `10s` bis `30min` | `5min` |
| `prealarm.cooldown` | die Pause nach einem Voralarm, in der kein neuer beginnt | `0s` bis `1h` | `5min` |
| `prealarm.escalate` | der Voralarm wird zum Einbruchalarm: ein zweiter, anderer Außenmelder innerhalb von `prealarm.window`, oder ein Melder, der `prealarm.sustain` lang ohne Unterbrechung aktiv ist | `true`, `false` | `false` |
| `prealarm.window` | die Zeit, in der ein zweiter Außenmelder eskaliert | `10s` bis `10min` | `2min` |
| `prealarm.sustain` | wie lange ein Außenmelder ohne Unterbrechung aktiv sein muss, um zu eskalieren; `0s`: nie | `0s`, oder `30s` bis `30min` | `3min` |
| `sensors` | die Melder, höchstens 250 | eine Liste | keine |
| `outputs` | die Signalgeber, höchstens 32 | eine Liste | keine |
| `controls` | die Bedienteile, höchstens 64 | eine Liste | keine |

Zwei der Schalter hießen anders, bevor es Bedienteile gab, und eine Datei, die sie noch so nennt,
wird gelesen: `rpc_may_disarm` (Clients durften unscharf schalten, stummschalten und bestätigen und
immer scharf schalten) als `rpc_may_arm`, und `programs_may_bypass` als `controls_may_bypass`. `true`
bleibt `true`: ein Bereich, dessen Clients unscharf schalten durften, lässt sie scharf und unscharf
schalten; einer, dessen Clients nur scharf schalten durften, lässt sie nicht mehr scharf schalten,
bis der Schalter gesetzt ist. Eine Datei, die einen Schalter unter beiden Namen nennt, wird
abgelehnt. Die Seite schreibt die heutigen Namen.

Eine Dauer besteht aus ganzen Stunden, Minuten und Sekunden, in dieser Reihenfolge: `30s`, `5min`,
`1h`, `1min30s`. 3 Minuten sind als Alarmdauer üblich; das ist eine Konvention, kein Gesetz.

## Melder

Ein Melder ist ein Datenpunkt und die Angabe, welche seiner Werte als aktiv zählen.

| Schlüssel | Bedeutung |
| --- | --- |
| `datapoint` | `Schnittstelle/ADRESSE:KANAL/PARAMETER`; einmal je Bereich. Nötig |
| `name` | wie Alarmprotokoll und Ablehnungen den Melder nennen; ohne Angabe der Datenpunkt |
| `kind` | `door` (Tür), `window` (Fenster), `motion` (Bewegung), `tamper` (Sabotage), `hazard` (Gefahr: Rauch, Wasser), `panic` (Panik) oder `outdoor` (Außen, ein Melder des Voralarms). Nötig |
| `levels` | in welchen Stufen der Melder überwacht wird: `perimeter` (Hüllschutz), `full` (Vollschutz) oder beide. Nötig, außer der Melder ist immer aktiv: der hat keine |
| `entry_delay` | `true`: mit Eingangsverzögerung - ein Auslösen startet die Verzögerung statt des Alarms |
| `always` | `true`: immer aktiv, ob der Bereich scharf ist oder nicht. Gefahren- und Panikmelder sind es immer; der Schlüssel ist für die anderen (eine Tresortür) |
| `may_be_open` | `true`: darf beim Scharfschalten offen sein; der Melder wird überwacht, sobald er geschlossen ist |
| `silent` | `true`: der Alarm dieses Panikmelders ist still |
| `active` | die Werte, die als aktiv zählen: `true`, `false`, Zahlen, Texte. Ohne Angabe: `true` und jede Zahl außer 0 (bei einer Liste: jeder Eintrag außer dem ersten) |
| `token` | das Geheimnis eines Webhook-Melders: 32 bis 64 Zeichen aus `A-Z a-z 0-9 _ -`, einmal im System. Nötig für einen Webhook-Melder, keins für einen anderen |
| `allow` | die Adressen und Adressbereiche, von denen ein Webhook-Melder aufgerufen werden darf, höchstens 16 (`192.168.1.20`, `192.168.30.0/24`, auch IPv6); ohne Angabe: von überall |

- Tür-, Fenster- und Bewegungsmelder lösen einen Einbruchalarm aus (`intrusion`), ein Sabotagemelder
  einen Sabotagealarm, ein Gefahrenmelder einen Gefahrenalarm, ein Panikmelder einen Panikalarm.
- Eingangsverzögerung, `may_be_open` und Stufen gibt es nur für Melder, die im scharfen Bereich
  überwacht werden; ein Sabotagemelder hat weder Eingangsverzögerung noch `may_be_open`.
- Mit `active` zählt etwa "gekippt" eines Fenstergriffs als geschlossen: nur den Wert für "offen"
  angeben. Ein Eintrag aus der Liste eines Datenpunkts wird mit seinem Namen oder seiner Nummer
  genannt; siehe [Die Geräte](geraete.md#werte-mit-namen-oder-mit-nummer).
- Bei einem Datenpunkt, der nur Ereignisse meldet (ein Tastendruck), zählt jedes Ereignis als ein
  Auslösen; er kann nur ein Panikmelder sein.
- Ein `outdoor`-Melder hat keine Stufen und keinen der Schalter: er zählt, solange der Bereich im
  Vollschutz scharf ist, für einen Voralarm – einen Alarm nur mit `prealarm.escalate`; siehe
  [Der Zustandsautomat](zustandsautomat.md#der-voralarm). Sabotagekontakt und Erreichbarkeit seines
  Geräts sind Warnungen, nie ein Alarm.
- Ein **Webhook-Melder** ist eine Kamera, die eine Adresse aufruft: sein Datenpunkt ist
  `Webhook/<id>:1/MOTION` (die id aus Kleinbuchstaben, Ziffern und Bindestrichen), seine Art
  `outdoor`, und er hat ein `token`; die Adresse ist `/hooks/alarm/<token>` auf dem System,
  außerhalb seiner Anmeldung. Das Token steht in dieser Datei; die Seite zeigt es nur Administratoren.
- Sabotagekontakt, Erreichbarkeit und Batterie jedes Geräts, das hier einen Melder hat, werden
  überwacht, ohne dass sie aufgeführt sind.

## Signalgeber

| Schlüssel | Bedeutung |
| --- | --- |
| `channel` | `Schnittstelle/ADRESSE:KANAL`; einmal im System: ein Signalgeber gehört zu einem Bereich. Nötig |
| `name` | wie das Alarmprotokoll den Signalgeber nennt; ohne Angabe der Kanal |
| `type` | `siren` (Sirene), `light` (Licht), `switch` (Schalter) oder `player` (MP3-Player). Nötig |
| `on` | bei welchen Alarmarten der Signalgeber reagiert: `intrusion` (Einbruch), `tamper` (Sabotage), `panic` (Panik), `hazard` (Gefahr); mindestens eine, außer `prealarm` ist gesetzt |
| `not_when_silent` | `true`: nichts bei stillem Alarm. Ohne Angabe zeigt sich das optische Signal einer Sirene oder eines Lichts auch bei stillem Alarm; ein akustisches nie |
| `confirm` | `true`: die Sirene spielt ihre eigenen Töne beim Scharf- und Unscharfschalten und während der Verzögerungen |
| `prealarm` | `true`: auch bei einem Voralarm an – ein Licht und das Lichtsignal einer Sirene für `prealarm.duration`, ebenso ein Schalter oder Player; eine Sirene tönt dabei nie |
| `values` | die eigenen Einstellungen des Signalgebers: Ton und Lichtmuster einer Sirene, die Helligkeit eines Dimmers, bei einem Player `SOUNDFILE` (0 bis 253), `LEVEL` (die Lautstärke, mehr als 0 bis 1) und `DURATION_VALUE` (seine eigene Dauer, 1 bis 600 Sekunden); siehe [Die Geräte](geraete.md#signalgeber) |

- Eine **Sirene** tönt für die Alarmdauer und zeigt ihr optisches Signal bis zum Unscharfschalten,
  höchstens für die Lichtdauer.
- Ein **Licht** ist an bis zum Unscharfschalten, höchstens für die Lichtdauer.
- Ein **Schalter** ist für die Alarmdauer an und zählt als akustisch (eine externe Sirene): nie bei
  stillem Alarm.
- Ein **Player** spielt seine Klangdatei für die Alarmdauer oder für sein eigenes `DURATION_VALUE`,
  wenn das kürzer ist; er zählt als akustisch wie ein Schalter.
- Jeder Signalgeber wird mit einer Zeitbegrenzung eingeschaltet und beim Unscharfschalten und bei
  "Sirene stummschalten" gestoppt.
- Welche Kanäle was sein können und was an sie gesendet wird: [Die Geräte](geraete.md).

## Bedienteile

Ein Bedienteil ist eine Taste – einer Fernbedienung, einer Schlüsselbundfernbedienung, eines
Wandtasters – oder ein Code eines Keypads: ein Datenpunkt, der einen Tastendruck meldet, und was der
Tastendruck tut.

| Schlüssel | Bedeutung |
| --- | --- |
| `datapoint` | `Interface/ADDRESS:CHANNEL/PARAMETER`: `PRESS_SHORT` einer Taste, `PRESS_LOCK` oder `PRESS_UNLOCK` eines Keypads; einmal je Bereich. Pflicht |
| `name` | so nennt das Alarmprotokoll das Bedienteil; ohne Namen der Datenpunkt |
| `action` | was ein Tastendruck tut: `arm_full`, `arm_perimeter`, `disarm` oder `panic`. Pflicht |

- Ein Bedienteil funktioniert immer: `rpc_may_arm` betrifft es nicht.
- Ein Tastendruck schaltet nur mit `controls_may_bypass` über Melder scharf, die nicht in Ordnung
  sind; ohne ihn wird das Scharfschalten abgelehnt und protokolliert.
- Der Kanal eines Bedienteils ist kein Kanal eines Melders, in diesem Bereich oder einem anderen:
  eine Taste ist Bedienteil oder Melder, nicht beides. Derselbe Datenpunkt kann Bedienteil mehrerer
  Bereiche sein.
- Der Code eines Keypads sind zwei Einträge: `PRESS_LOCK` seines Sperrkanals mit `arm_full` oder
  `arm_perimeter` und `PRESS_UNLOCK` seines Entsperrkanals mit `disarm`; siehe
  [Die Geräte](geraete.md#bedienteile).

## Was der Leser ablehnt

Die Dateien sind eine strenge Teilmenge von YAML: nur Blockstil (eine leere Liste ist `[]`), keine
Anker, Aliase oder Tags, ein Dokument, kein Schlüssel doppelt, kein Schlüssel, den das Format nicht
kennt. Eine abgelehnte Datei - mit Name und Zeile im Log - gibt es für die Alarmanlage nicht, bis sie
in Ordnung gebracht ist; die anderen Bereiche laufen. Dasselbe gilt für einen neunten Bereich, für
einen Bereich, dessen Signalgeber schon ein anderer Bereich hat, und für einen Bereich, dessen
Bedienteil auf einem Kanal liegt, der Melder eines anderen Bereichs ist.

Der Schreiber kennt nur eine Form: jede Einstellung des Bereichs, auch die Standardwerte; von einem
Melder, einem Signalgeber und einem Bedienteil nur, was von "nein" abweicht. Eine Datei lesen und wieder schreiben
ändert nichts an ihr.
