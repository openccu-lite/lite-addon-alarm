# Die Geräte

Die Alarmanlage liest ihre Melder und schaltet ihre Signalgeber über die Schnittstelle des Systems
(lite-rpc) mit dem Token des Addons; sie braucht das Recht, Geräte zu bedienen (`rpc:operate`), und
das Recht, sie zu konfigurieren (`rpc:configure`), für einen einzigen Aufruf: dem
Schnittstellenprozess zu sagen, welche Tasten sie verwendet (siehe [Bedienteile](#bedienteile)). Sie
ändert keine Einstellung eines Geräts. Sie spricht kein Gerät direkt an und lernt nichts an, konfiguriert nichts und
verknüpft nichts: das bleibt beim Homematic Manager.

Welcher Kanal was ist, steht in der Beschreibung des Kanals, wie der Schnittstellenprozess sie
liefert. Ein Gerätetyp, der hier nicht aufgeführt ist, funktioniert also, wenn sein Kanal die unten
genannten Datenpunkte hat.

## Melder

Wird ein Kanal als Melder gewählt, schlägt sein Typ Datenpunkt, Art und Stufen vor:

| Kanaltyp | Geräte (Beispiele) | Datenpunkt | Art | Zählt als aktiv |
| --- | --- | --- | --- | --- |
| `SHUTTER_CONTACT`, `TILT_SENSOR` | HmIP-SWDO, HmIP-SWDO-I, HmIP-SWDM; HM-Sec-SC, HM-Sec-SCo, HM-Sec-TiS | `STATE` | `window` (oder `door`) | `OPEN`; bei den klassischen `true` |
| `ROTARY_HANDLE_TRANSCEIVER`, `ROTARY_HANDLE_SENSOR` | HmIP-SRH; HM-Sec-RHS | `STATE` | `window` | `TILTED` und `OPEN` |
| `MULTI_MODE_INPUT_TRANSMITTER` | HmIP-FCI1, HmIP-FCI6 als Kontakteingänge | `STATE` | `window` (oder `door`) | `true` |
| `MOTIONDETECTOR_TRANSCEIVER`, `MOTION_DETECTOR` | HmIP-SMI, HmIP-SMI55, HmIP-SMO; HM-Sec-MDIR, HM-Sen-MDIR-O | `MOTION` | `motion` | `true` |
| `PRESENCEDETECTOR_TRANSCEIVER` | HmIP-SPI | `PRESENCE_DETECTION_STATE` | `motion` | `true` |
| `SMOKE_DETECTOR` (HmIP) | HmIP-SWSD | `SMOKE_DETECTOR_ALARM_STATUS` | `hazard` | `PRIMARY_ALARM` und `SECONDARY_ALARM` |
| `SMOKE_DETECTOR`, `SMOKE_DETECTOR_TEAM`, `SMOKE_DETECTOR_TEAM_V2` (klassisch) | HM-Sec-SD, HM-Sec-SD-2 und ihre Gruppen | `STATE` | `hazard` | `true` |
| `WATER_DETECTION_TRANSMITTER` | HmIP-SWD | `WATERLEVEL_DETECTED` oder `MOISTURE_DETECTED` | `hazard` | `true` |
| `WATERDETECTIONSENSOR` | HM-Sec-WDS | `STATE` | `hazard` | `WET` und `WATER` |
| `KEY_TRANSCEIVER`, `KEY` | Fernbedienungen, Wandtaster, Schlüsselbundfernbedienungen (HmIP-KRCA, HmIP-WRC2; HM-PB-2-WM55-2) | `PRESS_LONG` oder `PRESS_SHORT` | `panic` | jeder Tastendruck |

- Türen und Fenster werden für beide Stufen vorgeschlagen, Bewegung nur für den Vollschutz; Gefahren-
  und Panikmelder sind immer aktiv.
- Ein Bewegungsmelder draußen (HmIP-SMO, HM-Sen-MDIR-O) wird wie jeder andere als `motion`
  vorgeschlagen: wählen Sie die Art `outdoor`, um ihn zu einem Melder des Voralarms zu machen.
- `INTRUSION_ALARM` des Rauchmelders - der Ton, den er als Teil einer Sirenengruppe gibt - ist kein
  Rauchalarm und zählt nicht.
- Jeder andere Datenpunkt jedes Kanals kann ein Melder sein: mit den Werten, die als aktiv zählen,
  in die Datei schreiben.

### Werte mit Namen oder mit Nummer

Ein Datenpunkt, der eine Liste ist - `CLOSED` und `OPEN` eines Fensterkontakts, `CLOSED`, `TILTED`
und `OPEN` eines Griffs, der Alarmstatus des Rauchmelders -, lässt sich in `active` auf beide Arten
nennen: mit dem Namen des Eintrags oder mit seiner Nummer, von 0 an gezählt. Ohne `active` zählt
jeder Eintrag außer dem ersten. Soll ein gekippter Griff als geschlossen zählen: `active: [OPEN]`.

Ein Name, den die Liste des Datenpunkts nicht hat, wird beim Speichern des Bereichs abgelehnt. In
einer von Hand bearbeiteten Datei fällt er beim Start auf: der Melder bleibt dann **unbekannt** -
auf der Seite sichtbar, und der Bereich wird nicht über ihn hinweg scharf -, statt nie aktiv zu sein.

### Tasten

Ein Tastendruck hat keinen Zustand: er wird gemeldet, wenn er geschieht, und steht danach für
nichts. Jeder gemeldete Tastendruck zählt als ein Auslösen; was das System von einem früheren noch
weiß, wird beim Start nicht gelesen. Eine Taste kann nur ein `panic`-Melder sein und nennt keine
Werte in `active`.

Eine Taste, die scharf und unscharf schaltet, ist kein Melder, sondern ein Bedienteil, siehe unten;
eine Taste ist das eine oder das andere.

## Bedienteile

Die Bedienteile eines Bereichs sind Datenpunkte dieser Art – ein Tastendruck, der gemeldet und nie
gelesen wird:

| Kanaltyp | Tastendruck | Geräte |
| --- | --- | --- |
| `KEY_TRANSCEIVER`, `MULTI_MODE_INPUT_TRANSMITTER` | `PRESS_SHORT` | HmIP-Fernbedienungen, Schlüsselbundfernbedienungen und Wandtaster (HmIP-KRCA, -KRC4, -WRC2, -WRC6, -BRC2), Eingänge im Tastermodus |
| `KEY`, `VIRTUAL_KEY` | `PRESS_SHORT` | die klassischen (HM-RC-4-2, HM-RC-Sec4-2, HM-RC-Key4-2, HM-PB-2-WM55 und ihre Verwandten), die virtuellen Tasten des Systems |
| `ACCESS_TRANSCEIVER` | `PRESS_LOCK`, `PRESS_UNLOCK` | das Keypad HmIP-WKP |

- **Nur der kurze Tastendruck.** Ein langer Tastendruck wird wieder und wieder gemeldet, solange die
  Taste gehalten wird; ein Scharfschalten darf nicht davon abhängen, wie lange ein Daumen auf einer
  Taste liegt. `PRESS_LONG` bleibt dem Panikmelder.
- **Jeder gemeldete Tastendruck zählt einmal**, wenn er ankommt. Was das System von einem früheren
  noch weiß, wird beim Start nicht gelesen, und ein Tastendruck, während das Addon nicht lief, ist
  verloren: nichts wird verspätet scharf oder unscharf geschaltet.
- **Das Keypad** prüft seine Codes selbst und hat je Code zwei Kanäle: die Kanäle 1 und 2 sind
  Sperren und Entsperren des ersten Codes, 3 und 4 des zweiten, bis 15 und 16 für den achten. Das
  Sperren schaltet in der Stufe scharf, die die Datei des Bereichs nennt, das Entsperren unscharf.
  Ein Code verlässt das Keypad nie.
- **Überwachung:** Batterie, Erreichbarkeit und Sabotagekontakt des Geräts eines Bedienteils werden
  wie bei einem Melder gelesen und sind Hinweise, nie ein Alarm.
- Ein Datenpunkt, der kein gemeldeter Tastendruck ist, oder ein anderer Tastendruck als diese drei
  wird beim Speichern des Bereichs abgelehnt; in einer von Hand bearbeiteten Datei steht es beim
  Start im Protokoll des Dienstes, und er tut nichts.

**HmIP-Tasten wird gesagt, dass sie verwendet werden.** Eine HmIP-Taste meldet ihre Tastendrücke an
das System nur, solange jemand gesagt hat, dass ihr Datenpunkt verwendet wird; auf einer CCU sagt es
die Logikschicht für die Tasten, die ihre Programme verwenden. Hier sagt es die Alarmanlage selbst mit
`reportValueUsage` (Kanal, Datenpunkt, Anzahl) auf `HmIP-RF` für jedes `PRESS_SHORT`,
`PRESS_LONG`, `PRESS_LOCK` und `PRESS_UNLOCK` ihrer Bedienteile und Tastenmelder – beim Start und
immer, wenn sich die Datei eines Bereichs ändert; die Anzahl ist, wie oft die Bereiche ihn verwenden,
0, wenn die letzte Verwendung wegfiel. Der Schnittstellenprozess hält eine Anzahl je Datenpunkt, wer
sie auch setzt: ein anderes Addon, das dieselbe Taste verwendet, erfährt davon nichts, und eine hier
entfernte Taste geht auf 0, auch wenn sich noch etwas anderes auf sie verlässt – sagen Sie es dort
noch einmal. Eine Verwendung, die wegfiel, während das Addon nicht lief, wird nicht zurückgenommen.
Ein Gerät, das erst erreicht werden muss (der Prozess antwortet „nein“), wird alle 10 Minuten wieder
gefragt. Klassische (BidCos-RF) Tasten melden ohne das.

Ob eine batteriebetriebene HmIP-Fernbedienung dann ihre Tastendrücke meldet, bleibt Sache des Geräts:
eine Taste, deren Tastendrücke nicht in der Spalte „Letzte Betätigung“ erscheinen, hört auch die
Alarmanlage nicht.

## Lesen beim Start und nach einer Unterbrechung

Beim Start und immer dann, wenn Werte verpasst worden sein können - ein Schnittstellenprozess wurde
neu gestartet, der Ereignisstrom hat den Anschluss verloren, das System wurde neu gestartet, ein
Gerät kam hinzu -, wird alles neu gelesen, in dieser Reihenfolge:

1. die Beschreibungen der Kanäle;
2. die Zustände der Geräte: Sabotagekontakt, Erreichbarkeit, Batterie;
3. die Werte der Melder;
4. und erst dann gilt die Schnittstelle als verbunden.

Bis der Wert eines Melders da ist, ist der Melder **unbekannt**: der Bereich ist nicht bereit, und
ein scharfer Bereich nennt den Melder als wartend.

- Die Werte kommen aus dem Zustandsspeicher des Systems: ein Lesevorgang, nichts geht über Funk. Ein
  Wert, den der Speicher nach einem Neustart des Systems aus seiner Datei zurückgelesen hat, zählt
  als Wert: es ist der letzte, den das System kennt.
- Was der Speicher nicht hält, wird beim Schnittstellenprozess erfragt, wo das keine Funkzeit
  kostet: bei Homematic IP und beim Wartungskanal jedes Geräts. **Ein klassischer Melder mit
  Batterie wird nie gefragt;** er ist unbekannt, bis er sich meldet - bei seiner nächsten Änderung
  oder seiner nächsten zyklischen Meldung.
- Solange ein Schnittstellenprozess nicht läuft, ist der Bereich nicht bereit, und kein Melder daran
  zählt als geschlossen. Das wird protokolliert (`interface_down`, `interface_up`) und ist nie ein
  Alarm.

## Überwachung

Sabotagekontakt, Erreichbarkeit und Batterie jedes Geräts, das in einem Bereich einen Melder oder
einen Signalgeber hat, werden überwacht, ohne dass sie in der Datei stehen:

| Datenpunkt | Wo | Bedeutet |
| --- | --- | --- |
| `SABOTAGE` | Wartungskanal `:0` (Homematic IP) | Sabotagekontakt offen |
| `ERROR` mit dem Eintrag `SABOTAGE` | der Kanal des Melders selbst (klassisch: HM-Sec-SC, HM-Sec-RHS, HM-Sec-MDIR) | Sabotagekontakt offen |
| `ERROR_SABOTAGE` | Wartungskanal oder Kanal des Signalgebers (klassisch: HM-Sec-SFA-SM) | Sabotagekontakt offen |
| `UNREACH` | Wartungskanal `:0` | das Gerät antwortet nicht |
| `LOW_BAT`, klassisch `LOWBAT` | Wartungskanal `:0`; bei klassischen Meldern auch ihr eigener Kanal | Batterie schwach |

Was daraus folgt, ist Sache des Zustandsautomaten: ein Sabotagealarm im scharfen Bereich, sonst eine
Warnung; siehe [Der Zustandsautomat](zustandsautomat.md#alarme). Ein Gerät ohne Sabotagekontakt hat
keinen, der überwacht werden könnte.

## Signalgeber

| Typ | Was der Kanal braucht | Einschalten | Ausschalten |
| --- | --- | --- | --- |
| `siren` | `ACOUSTIC_ALARM_SELECTION`, `OPTICAL_ALARM_SELECTION`, `DURATION_UNIT` und `DURATION_VALUE` (HmIP-ASIR und ihre Verwandten, wo deren Kanal dieselben vier hat) | Ton, Lichtmuster und Dauer in einem Befehl | beides abgeschaltet, für eine Sekunde |
| `light` | `STATE` oder `LEVEL`, und `ON_TIME` | `STATE` true oder der `LEVEL`, mit `ON_TIME` | `STATE` false, `LEVEL` 0 |
| `switch` | `STATE` oder `LEVEL`, und `ON_TIME` | `STATE` true oder der `LEVEL`, mit `ON_TIME` | `STATE` false, `LEVEL` 0 |
| `player` | `SOUNDFILE`, `LEVEL`, `REPETITIONS` (mit `REPETITIONS_014`), `DURATION_UNIT` und `DURATION_VALUE` (der `ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER` des HmIP-MP3P, Kanäle 2 bis 4) | Klangdatei, Lautstärke, `REPETITIONS_014` und die Dauer in Sekunden in einem Befehl | `LEVEL` 0 für eine Sekunde |

- **Ein Kanal ohne `ON_TIME` wird nicht als Licht oder Schalter genommen.** Nichts wird
  eingeschaltet, was sich nicht selbst ausschaltet: Wired-Schaltaktoren ohne Einschaltdauer,
  Jalousien, Türschlösser und die eigenen Kanäle der Signalleuchten werden abgelehnt.
- `values` einer Sirene: `ACOUSTIC_ALARM_SELECTION` und `OPTICAL_ALARM_SELECTION`, jeweils ein Eintrag
  aus der Liste der Sirene mit Namen oder Nummer. Ohne sie tönt die Sirene mit `FREQUENCY_RISING` und
  zeigt `BLINKING_ALTERNATELY_REPEATING`. Ein Eintrag für "kein Signal" (`DISABLE_ACOUSTIC_SIGNAL`,
  `DISABLE_OPTICAL_SIGNAL`) lässt diese Hälfte weg.
- `values` eines Lichts oder Schalters an einem Dimmer: `LEVEL`, mehr als 0 und höchstens 1; ohne
  Angabe 1.
- `values` eines Players: `SOUNDFILE`, die Nummer der Datei (0 der eigene Klang des Players, 1 bis 252
  die Dateien auf seiner Karte, 253 eine zufällige), ohne Angabe 1; `LEVEL`, die Lautstärke, mehr als
  0 und höchstens 1, ohne Angabe 0,5; `DURATION_VALUE`, seine eigene Dauer in Sekunden (1 bis 600),
  genommen, wenn sie kürzer ist als die Zeit, die der Alarm gibt. Der Klang wird höchstens
  `REPETITIONS_014`-mal wiederholt, `INFINITE_REPETITIONS` wird nie gesendet – so endet ein Klang auch
  dort, wo die Dauer ihn nicht beenden sollte. Der Leuchtring des Players (`DIMMER_VIRTUAL_RECEIVER`)
  nimmt kein `ON_TIME` und ist kein Signalgeber.
- Ein Stopp trägt nie die Dauer 0.
- Nicht verwendet: die eigenen Alarmzonen der Sirenen und Direktverknüpfungen, Rauchmelder als
  Signalgeber, Signalleuchten und Soundmodule als eingebaute Signalgeber - die letzten beiden steuern
  Programme auf den Zustand des Bereichs.

### Bestätigungstöne

Mit `confirm: true` spielt eine Sirene ihre eigenen Töne:

| Wann | Ton | Lichtsignal |
| --- | --- | --- |
| unscharf | `DISARMED` | `CONFIRMATION_SIGNAL_0` |
| scharf, Hüllschutz | `INTERNALLY_ARMED` | `CONFIRMATION_SIGNAL_1` |
| scharf, Vollschutz | `EXTERNALLY_ARMED` | `CONFIRMATION_SIGNAL_2` |
| Ausgangsverzögerung, Hüllschutz | `DELAYED_INTERNALLY_ARMED` | keins |
| Ausgangsverzögerung, Vollschutz | `DELAYED_EXTERNALLY_ARMED` | keins |
| Eingangsverzögerung | `DELAYED_EXTERNALLY_ARMED` | keins |

Die Töne für einen Augenblick bekommen drei Sekunden, die Töne einer Verzögerung deren Länge. Die
Liste der Sirene hat keinen Ton für die Eingangsverzögerung; gespielt wird ihr Ton für eine laufende
Verzögerung. Eine Sirene, die gerade einen Alarm gibt, spielt keinen Ton.

## Zeitbegrenzungen

- Jeder Befehl, der etwas einschaltet, trägt eine Zeitbegrenzung: die Dauer einer Sirene oder eines
  Players, `ON_TIME` eines Schalters oder Lichts. Das Gerät schaltet sich selbst aus, was auch immer danach mit dem
  System geschieht.
- Die Begrenzung wird in ganzen Sekunden angegeben und nie aufgerundet; ein Befehl, der warten
  musste, geht mit der Zeit hinaus, die von seiner Begrenzung noch übrig ist, nicht mit der, die er
  bekam. Ist weniger als eine Sekunde übrig, geht er als Stopp hinaus.
- Bevor ein Befehl hinausgeht, wird er noch einmal geprüft, getrennt von dem Code, der ihn gebaut
  hat: ohne Zeitbegrenzung von mindestens einer Sekunde oder mit einer längeren, als das Modell
  erlaubt (10 Minuten Ton, eine Stunde Licht), wird er nicht gesendet.

## Reihenfolge, Pausen und neue Versuche

- Befehle gehen je Schnittstelle nacheinander hinaus, jeder wartet auf seine Antwort.
- **Stopps gehen zuerst** und warten nicht. Dann Alarmsignale, dann Bestätigungstöne; vor jedem von
  diesen liegt an einer Funkschnittstelle eine Pause von 0,3 s, damit aus einem Alarm kein Schwall
  auf dem Funkkanal wird.
- Je Signalgeber wartet nur der neueste Befehl. Ein Stopp, dem ein Ton folgt, ist der Ton; wird der
  Ton dann doch nicht gesendet, wird es der Stopp. Der letzte Stopp geht nie verloren.
- **Ein Stopp, der fehlschlägt, wird wiederholt:** nach 5, 10, 20 und 40 Sekunden, dann jede Minute -
  mindestens zwei Minuten lang und solange der Signalgeber noch an sein kann. Kommt die Schnittstelle
  zurück, sofort.
- Ein Alarmsignal, das fehlschlägt, wird wiederholt, solange seine Zeit läuft. Ein Bestätigungston
  nicht.
- Ein Fehlschlag steht auf der Seite und im Alarmprotokoll (`output_failed`, `output_ok`).

## Duty Cycle

Der Duty Cycle der Funkmodule wird einmal je Minute gelesen. Ab 80 % werden Bestätigungstöne
weggelassen; Alarmsignale und Stopps werden immer gesendet. Lehnt das Modul einen Stopp ab, weil
seine Sendezeit verbraucht ist, wird der Stopp wie oben wiederholt, und jeder Signalgeber ist
spätestens mit seiner eigenen Zeitbegrenzung aus.

## Was abgelehnt wird

Wird ein Bereich gespeichert, wird er an den Geräten gemessen, die das System hat:

- ein Melder, dessen Kanal oder Datenpunkt das System nicht hat oder dessen `active` einen Wert
  nennt, den der Datenpunkt nicht haben kann;
- ein Signalgeber, dessen Kanal es nicht gibt, der nicht kann, was sein Typ verlangt (eine `siren`,
  die keine Sirene ist, ein `light` oder `switch` ohne `ON_TIME`, ein `player`, der kein MP3-Player
  ist), oder der seine `values` nicht hat;
- eine Sirene mit `confirm: true`, deren Liste die Töne fehlen.

Eine von Hand bearbeitete Datei wird nicht von der Seite gespeichert, deshalb fällt dasselbe beim
Start auf: ein solcher Melder bleibt unbekannt, und ein solcher Signalgeber wird vom ersten Stopp an,
den er bekommt, als gestört gezeigt - nicht erst, wenn ein Alarm ihn braucht.

## Nicht an einem Gerät erprobt

Auf dem Prüftisch stand keine Sirene. Was die Alarmanlage einer Sirene sendet, beruht auf den
Beschreibungen der Sirenen selbst und wird von Tests gegen eine simulierte gehalten. An einer echten
noch zu hören und zu sehen:

- wie jeder Bestätigungston und jedes Lichtsignal ist und wie lange es dauert;
- Dauern über 65 Sekunden bei alter Sirenen-Firmware;
- ob das optische Signal eine Stunde läuft, wenn es so verlangt wird;
- die eigenen Grenzen der Außensirene;
- das Keypad HmIP-WKP: auf dem Prüftisch stand keines. Dass seine Sperr- und Entsperr-Ereignisse wie
  Tastendrücke ankommen und dass die Kanäle 1 und 2 zu seinem ersten Code gehören, ist allein aus
  seiner Beschreibung gelesen;
- ob eine HmIP-Fernbedienung oder Schlüsselbundfernbedienung ihre Tastendrücke meldet, sobald die
  Alarmanlage dem Schnittstellenprozess gesagt hat, dass die Taste verwendet wird (die virtuellen
  Tasten des Systems melden ohne das);
- der MP3-Player HmIP-MP3P: noch kein Player war auf dem Tisch. Was er gesendet bekommt, beruht auf
  seiner Beschreibung: dass `DURATION_VALUE` das Spielen beendet, dass der Klang darin wiederholt
  wird und dass `LEVEL` 0 stoppt, was spielt, ist an einem echten zu hören.
