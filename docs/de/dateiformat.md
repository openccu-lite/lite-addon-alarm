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
rpc_may_disarm: false
programs_may_bypass: false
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
  - channel: BidCos-RF/OEQ7654321:1
    type: switch
    on:
      - intrusion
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
| `rpc_may_disarm` | Clients der lite-rpc-Schnittstelle dürfen unscharf schalten, stummschalten und bestätigen (scharf schalten dürfen sie immer) | `true`, `false` | `false` |
| `programs_may_bypass` | ein Programm darf trotz offener Melder scharf schalten | `true`, `false` | `false` |
| `sensors` | die Melder, höchstens 250 | eine Liste | keine |
| `outputs` | die Signalgeber, höchstens 32 | eine Liste | keine |

Eine Dauer besteht aus ganzen Stunden, Minuten und Sekunden, in dieser Reihenfolge: `30s`, `5min`,
`1h`, `1min30s`. 3 Minuten sind als Alarmdauer üblich; das ist eine Konvention, kein Gesetz.

## Melder

Ein Melder ist ein Datenpunkt und die Angabe, welche seiner Werte als aktiv zählen.

| Schlüssel | Bedeutung |
| --- | --- |
| `datapoint` | `Schnittstelle/ADRESSE:KANAL/PARAMETER`; einmal je Bereich. Nötig |
| `name` | wie Alarmprotokoll und Ablehnungen den Melder nennen; ohne Angabe der Datenpunkt |
| `kind` | `door` (Tür), `window` (Fenster), `motion` (Bewegung), `tamper` (Sabotage), `hazard` (Gefahr: Rauch, Wasser) oder `panic` (Panik). Nötig |
| `levels` | in welchen Stufen der Melder überwacht wird: `perimeter` (Hüllschutz), `full` (Vollschutz) oder beide. Nötig, außer der Melder ist immer aktiv: der hat keine |
| `entry_delay` | `true`: mit Eingangsverzögerung - ein Auslösen startet die Verzögerung statt des Alarms |
| `always` | `true`: immer aktiv, ob der Bereich scharf ist oder nicht. Gefahren- und Panikmelder sind es immer; der Schlüssel ist für die anderen (eine Tresortür) |
| `may_be_open` | `true`: darf beim Scharfschalten offen sein; der Melder wird überwacht, sobald er geschlossen ist |
| `silent` | `true`: der Alarm dieses Panikmelders ist still |
| `active` | die Werte, die als aktiv zählen: `true`, `false`, Zahlen, Texte. Ohne Angabe: `true` und jede Zahl außer 0 (bei einer Liste: jeder Eintrag außer dem ersten) |

- Tür-, Fenster- und Bewegungsmelder lösen einen Einbruchalarm aus (`intrusion`), ein Sabotagemelder
  einen Sabotagealarm, ein Gefahrenmelder einen Gefahrenalarm, ein Panikmelder einen Panikalarm.
- Eingangsverzögerung, `may_be_open` und Stufen gibt es nur für Melder, die im scharfen Bereich
  überwacht werden; ein Sabotagemelder hat weder Eingangsverzögerung noch `may_be_open`.
- Mit `active` zählt etwa "gekippt" eines Fenstergriffs als geschlossen: nur den Wert für "offen"
  angeben. Ein Eintrag aus der Liste eines Datenpunkts wird mit seinem Namen oder seiner Nummer
  genannt; siehe [Die Geräte](geraete.md#werte-mit-namen-oder-mit-nummer).
- Bei einem Datenpunkt, der nur Ereignisse meldet (ein Tastendruck), zählt jedes Ereignis als ein
  Auslösen; er kann nur ein Panikmelder sein.
- Sabotagekontakt, Erreichbarkeit und Batterie jedes Geräts, das hier einen Melder hat, werden
  überwacht, ohne dass sie aufgeführt sind.

## Signalgeber

| Schlüssel | Bedeutung |
| --- | --- |
| `channel` | `Schnittstelle/ADRESSE:KANAL`; einmal im System: ein Signalgeber gehört zu einem Bereich. Nötig |
| `name` | wie das Alarmprotokoll den Signalgeber nennt; ohne Angabe der Kanal |
| `type` | `siren` (Sirene), `light` (Licht) oder `switch` (Schalter). Nötig |
| `on` | bei welchen Alarmarten der Signalgeber reagiert: `intrusion` (Einbruch), `tamper` (Sabotage), `panic` (Panik), `hazard` (Gefahr); mindestens eine. Nötig |
| `not_when_silent` | `true`: nichts bei stillem Alarm. Ohne Angabe zeigt sich das optische Signal einer Sirene oder eines Lichts auch bei stillem Alarm; ein akustisches nie |
| `confirm` | `true`: die Sirene spielt ihre eigenen Töne beim Scharf- und Unscharfschalten und während der Verzögerungen |
| `values` | die eigenen Einstellungen des Signalgebers: Ton und Lichtmuster einer Sirene, die Helligkeit eines Dimmers; siehe [Die Geräte](geraete.md#signalgeber) |

- Eine **Sirene** tönt für die Alarmdauer und zeigt ihr optisches Signal bis zum Unscharfschalten,
  höchstens für die Lichtdauer.
- Ein **Licht** ist an bis zum Unscharfschalten, höchstens für die Lichtdauer.
- Ein **Schalter** ist für die Alarmdauer an und zählt als akustisch (eine externe Sirene): nie bei
  stillem Alarm.
- Jeder Signalgeber wird mit einer Zeitbegrenzung eingeschaltet und beim Unscharfschalten und bei
  "Sirene stummschalten" gestoppt.
- Welche Kanäle was sein können und was an sie gesendet wird: [Die Geräte](geraete.md).

## Was der Leser ablehnt

Die Dateien sind eine strenge Teilmenge von YAML: nur Blockstil (eine leere Liste ist `[]`), keine
Anker, Aliase oder Tags, ein Dokument, kein Schlüssel doppelt, kein Schlüssel, den das Format nicht
kennt. Eine abgelehnte Datei - mit Name und Zeile im Log - gibt es für die Alarmanlage nicht, bis sie
in Ordnung gebracht ist; die anderen Bereiche laufen. Dasselbe gilt für einen neunten Bereich und für
einen Bereich, dessen Signalgeber schon ein anderer Bereich hat.

Der Schreiber kennt nur eine Form: jede Einstellung des Bereichs, auch die Standardwerte; von einem
Melder und einem Signalgeber nur, was von "nein" abweicht. Eine Datei lesen und wieder schreiben
ändert nichts an ihr.
