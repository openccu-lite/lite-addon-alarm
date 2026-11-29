# Alarm: das Handbuch

Alarm ist eine Alarmanlage für openccu-lite: Bereiche, die als Ganzes scharf und unscharf geschaltet werden, zwei Scharfstufen, Eingangs- und Ausgangsverzögerung, Sirenen und Lichter, die immer von selbst wieder ausgehen, ein Alarmspeicher und ein Alarmprotokoll. Dieses Handbuch folgt der Seite: zuerst die Übersicht, dann die Bereiche, ihre Melder und Signalgeber und das Protokoll. Die ?-Symbole der Seite öffnen den Abschnitt zu dem, neben dem sie stehen.

## <a id="overview"></a>Überblick

Die Seite hat sechs Orte, in der Leiste an ihrer linken Seite: **Übersicht**, **Bereiche**, **Melder**, **Signalgeber**, **Bedienteile** und **Alarmprotokoll**. Der Knopf oben in der Leiste klappt sie auf ihre Symbole ein; am Telefon sind die Symbole das, was zu sehen ist, und der Knopf öffnet die Leiste über der Seite. Die Listen der Melder, der Signalgeber und das Alarmprotokoll sind Tabellen: ein Klick auf eine Spaltenüberschrift sortiert danach, das Suchfeld sucht in allen Spalten. Die Adresse nennt den Ort und bei Meldern und Signalgebern den Bereich: ein Neuladen bleibt, wo es war, ein Lesezeichen öffnet die Stelle, und Zurück und Vor des Browsers gehen durch, was gezeigt wurde.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/dashboard-dark.png"><img alt="Die Übersicht mit zwei Bereichen" src="../screenshots/de/dashboard.png"></picture>

Das Einrichten braucht vier Schritte:

1. Unter **Bereiche** einen Bereich anlegen, zum Beispiel „Haus“.
2. Unter **Melder** die Tür- und Fensterkontakte, Bewegungsmelder und Rauchmelder dieses Bereichs hinzufügen.
3. Unter **Signalgeber** eine Sirene oder ein Licht hinzufügen und mit **Testen** ausprobieren.
4. In der Übersicht den Bereich scharf schalten, eine Tür öffnen und den Alarm sehen – dann unscharf schalten und bestätigen.

### <a id="not"></a>Was es nicht ist

- **Keine zertifizierte Alarmanlage.** Sie hat keine VdS- oder EN-50131-Klasse, und kein Versicherer erkennt sie an.
- **Kein Alarm, solange das System oder das Addon nicht läuft.** Die Melder melden an das System; ist es ausgeschaltet, startet es neu oder wird es aktualisiert, wird nichts überwacht. Ein Bereich, der scharf war, ist wieder scharf, wenn das System zurück ist.
- **Funk lässt sich stören.** Ein Melder, der nicht erreichbar ist, steht als Hinweis da und kann als Alarm zählen, wenn Sie das für den Bereich so wählen.
- **Die Zeit der Sirene wählen Sie,** zwischen 20 Sekunden und 10 Minuten. Üblich sind drei Minuten; Ihre Nachbarn und die Regeln Ihres Ortes entscheiden, was richtig ist.

## <a id="dashboard"></a>Die Übersicht

Jeder Bereich ist eine Tafel: der Zustand in großer Schrift mit seiner Farbe und seinem Bild, die Bereitschaft, der Platz des Alarms und drei Tasten, die immer an ihrer Stelle sind. Neben den Bereichen stehen die Hinweise und die neuesten Einträge des Alarmprotokolls. Auf einer Tafel bewegt sich nichts und nichts ändert seine Größe, wenn der Zustand wechselt: sie liest sich auf einem Wandtablet wie auf einem Telefon mit einem Blick.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/dashboard-phone-dark.png"><img alt="Die Übersicht auf einem Telefon" src="../screenshots/de/dashboard-phone.png"></picture>

### <a id="states"></a>Die Zustände

| Zustand | Bedeutung |
| --- | --- |
| **Unscharf** | Überwacht werden nur die Melder, die immer aktiv sind: Gefahrenmelder (Rauch, Wasser), Paniktaster und die, die Sie so markiert haben. |
| **Ausgangsverzögerung** | Der Bereich ist gleich scharf. Der Ring leert sich mit der Zeit, die bleibt: jetzt hinausgehen. |
| **Hüllschutz** | Scharf bei Anwesenheit: Türen und Fenster werden überwacht, Bewegungsmelder nicht. |
| **Vollschutz** | Scharf bei Abwesenheit: alle Melder werden überwacht. |
| **Eingangsverzögerung** | Ein Melder mit Eingangsverzögerung hat ausgelöst, meist die Haustür. Unscharf schalten, bevor der Ring leer ist, sonst folgt der Alarm. |
| **Alarm** | Ein Melder hat einen Alarm ausgelöst. Die Signalgeber tönen und leuchten für ihre Zeit. |

### <a id="arming"></a>Scharf und unscharf schalten

**Hüllschutz** und **Vollschutz** schalten den Bereich in dieser Stufe scharf, **Unscharf** schaltet ihn unscharf und stoppt jeden Signalgeber. Der kleine Punkt auf der Taste einer Stufe sagt, ob sie sich gerade scharf schalten lässt (grün) oder ein Melder im Weg ist (gelb). Die Zeile unter dem Zustand sagt dasselbe in Worten: „Bereit“ oder „Nicht bereit: 2 Melder offen“. Ihr Tooltip und der Platz des Alarms darunter nennen die Melder.

Um von einer Stufe in die andere zu wechseln, zuerst unscharf schalten.

### <a id="arm-anyway"></a>Trotzdem scharf schalten

Sind Melder nicht in Ordnung – offen, noch ohne Wert, mit offenem Sabotagekontakt, nicht erreichbar –, fragt das Scharfschalten zuerst. Der Dialog nennt genau diese Melder. **Trotzdem scharf schalten** schaltet den Bereich scharf und lässt genau sie aus, bis der Bereich unscharf geschaltet wird: sie sind *ausgeblendet* und lösen keinen Alarm aus. Das Alarmprotokoll nennt sie. Öffnet sich ein weiterer Melder, während der Dialog offen ist, erscheint der Dialog erneut mit der neuen Liste; nie wird über einen Melder hinweg scharf geschaltet, der Ihnen nicht gezeigt wurde.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/arm-anyway-dark.png"><img alt="Der Dialog, der die offenen Melder nennt" src="../screenshots/de/arm-anyway.png"></picture>

### <a id="alarm"></a>Der Alarm

Während eines Alarms ist die Tafel rot und nennt die Art des Alarms (Einbruch, Sabotage, Panik, Gefahr), den Melder, der zuerst ausgelöst hat, und die Zeit. **Sirene stummschalten** stoppt Ton und Licht sofort, mit einem Tippen und ohne Rückfrage; der Bereich bleibt scharf und der Alarm vermerkt. **Unscharf** stoppt ebenfalls alles.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/dashboard-alarm-dark.png"><img alt="Ein Bereich im Alarm" src="../screenshots/de/dashboard-alarm.png"></picture>

Die Sirenen hören nach der Alarmdauer von selbst auf, die Lichter nach der Lichtdauer; der Bereich ist dann wieder scharf, und eine neue Auslösung tönt erneut, so oft die Einstellung „Alarme je Scharfschaltung“ des Bereichs es sagt.

### <a id="alarm-memory"></a>Der Alarmspeicher

Nach einem Alarm behält die Tafel, was geschehen ist – „Alarmspeicher · Einbruch · Haustür · 21:14“ und wie viele Melder noch ausgelöst haben –, bis Sie **Bestätigen** drücken. Die Leiste an der Seite zählt die Bereiche mit einem Alarm, der nicht bestätigt ist, und führt zu ihnen.

### <a id="warnings"></a>Hinweise

Die Hinweise nennen, was nicht in Ordnung ist, das Schwerste zuerst: ein Zustand, der sich nicht schreiben ließ, eine Schnittstelle des Systems, die nicht verbunden ist (ihre Melder werden nicht überwacht), ein Signalgeber, dessen letzter Befehl fehlgeschlagen ist, ein offener Sabotagekontakt, ein Gerät, das nicht erreichbar ist, ein Melder noch ohne Wert, eine schwache Batterie.

### <a id="rights"></a>Wer was darf

Die Seite liegt hinter der Anmeldung des Systems, und was Sie dürfen, folgt Ihrer Stufe dort:

| Stufe im System | Auf der Seite |
| --- | --- |
| Lesen | sieht alles, ändert nichts: die Übersicht ist eine Ansicht |
| Bedienen, Konfigurieren | schaltet scharf und unscharf, schaltet stumm und bestätigt |
| Administrieren | ändert außerdem Bereiche, Melder, Signalgeber und Bedienteile und testet Signalgeber |

## <a id="areas"></a>Bereiche

Ein Bereich ist ein Teil des Hauses, der als Ganzes scharf und unscharf geschaltet wird – das Haus, die Garage, das Büro. Jeder hat seine eigenen Melder, Signalgeber, Zeiten und seinen Zustand. Ein System hat höchstens acht Bereiche. Ein Bereich lässt sich nur entfernen, solange er unscharf ist; sein Protokoll bleibt auf dem System.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/areas-dark.png"><img alt="Die Bereiche" src="../screenshots/de/areas.png"></picture>

### <a id="area-times"></a>Zeiten

| Einstellung | Bedeutung | Bereich |
| --- | --- | --- |
| Ausgangsverzögerung Hüllschutz | die Zeit zwischen dem Scharfschalten bei Anwesenheit und dem scharfen Zustand | 0 bis 300 Sekunden, meist 0 |
| Ausgangsverzögerung Vollschutz | die Zeit zum Hinausgehen nach dem Scharfschalten | 0 bis 300 Sekunden, meist 30 |
| Eingangsverzögerung | die Zeit zum Unscharfschalten, nachdem ein Melder mit Eingangsverzögerung ausgelöst hat | 0 bis 300 Sekunden |
| Alarmdauer | wie lange Sirenen tönen | 20 bis 600 Sekunden; üblich sind 180 |
| Lichtdauer | wie lange Lichter und das Licht einer Sirene an bleiben, wenn niemand unscharf schaltet | 1 bis 60 Minuten, nicht kürzer als die Alarmdauer |
| Alarme je Scharfschaltung | wie oft die Signalgeber zwischen Scharf- und Unscharfschalten anlaufen; weitere Auslösungen werden nur vermerkt | 1 bis 10 |

### <a id="area-switches"></a>Schalter

- **Stiller Alarm:** Einbruch-, Sabotage- und Panikalarme bleiben ohne Ton; Lichter zeigen sich weiter, wenn ein Signalgeber es nicht anders sagt. Gefahrenalarme (Rauch, Wasser) tönen immer.
- **Nicht erreichbar zählt als Alarm:** ein überwachter Melder, der im scharfen Zustand nicht mehr erreichbar ist, löst einen Sabotagealarm aus. Ohne den Schalter ist es ein Hinweis und ein Eintrag im Protokoll.
- **Scharf/Unscharf über lite-rpc erlauben:** Software, die mit dem System spricht – Programme des Logic-Addons, Node-RED, Home Assistant, eine MQTT-Brücke –, darf diesen Bereich scharf und unscharf schalten, seine Sirene stummschalten und seinen Alarm bestätigen. Ohne den Schalter wird der Bereich solcher Software nur gezeigt; einen Panikalarm kann sie trotzdem auslösen. Siehe [Programme und andere Software](#interface). Die [Bedienteile](#controls) des Bereichs brauchen diesen Schalter nicht: sie funktionieren immer.
- **Bedienteile dürfen trotzdem scharf schalten:** eine Taste oder der Code eines Keypads schaltet scharf, obwohl Melder offen sind; diese Melder werden ausgeblendet und im Protokoll genannt. Ohne den Schalter wird ein solches Scharfschalten abgelehnt, und das Protokoll sagt, welche Melder im Weg waren.

## <a id="sensors"></a>Melder

Die Melder eines Bereichs mit dem, was jeder ist, den Stufen, in denen er überwacht wird, seinem Zustand jetzt und wann er zuletzt ausgelöst hat. **Melder hinzufügen** listet die Kanäle Ihrer Geräte, die wie Melder aussehen – Kontakte, Fenstergriffe, Bewegungs- und Präsenzmelder, Rauch- und Wassermelder, Tasten –, mit den Namen, die sie im System haben. Art, Stufen und die Werte, die als ausgelöst zählen, werden vorgeschlagen; ändern Sie sie nach Bedarf. Jeder andere Datenpunkt lässt sich von Hand eintragen, als `Schnittstelle/ADRESSE:KANAL/PARAMETER`.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/sensors-dark.png"><img alt="Die Melder eines Bereichs" src="../screenshots/de/sensors.png"></picture>

Beim Speichern wird ein Melder am Gerät geprüft: ein Datenpunkt, den der Kanal nicht hat, oder ein Wert, den er nicht annehmen kann, wird abgelehnt und am Melder gesagt.

Sabotagekontakt, Erreichbarkeit und Batterie jedes Geräts, das in einem Bereich einen Melder oder Signalgeber hat, werden überwacht, ohne eingetragen zu sein.

### <a id="sensor-kinds"></a>Arten

| Art | Löst aus | Überwacht |
| --- | --- | --- |
| Tür, Fenster | einen Einbruchalarm | in beiden Stufen |
| Bewegung | einen Einbruchalarm | im Vollschutz |
| Sabotage | einen Sabotagealarm | in beiden Stufen |
| Gefahr (Rauch, Wasser) | einen Gefahrenalarm, der immer tönt | immer, scharf oder nicht |
| Panik | einen Panikalarm | immer, scharf oder nicht |

### <a id="sensor-switches"></a>Optionen

- **Mit Eingangsverzögerung:** eine Auslösung startet die Eingangsverzögerung statt des Alarms – für die Tür, durch die Sie hereinkommen.
- **Immer aktiv:** auch überwacht, solange der Bereich unscharf ist – ein Tresor, eine Kellertür.
- **Darf beim Scharfschalten offen sein:** hält den Bereich nicht vom Scharfschalten ab, solange er offen ist, und wird überwacht, sobald er schließt – ein gekipptes Badfenster.
- **Still:** der Alarm dieses Panikmelders bleibt ohne Ton.
- **Aktive Werte:** die Werte des Datenpunkts, die als ausgelöst zählen. Leer heißt „true und jede Zahl außer 0“.

### <a id="walk-test"></a>Der Gehtest

Gehen Sie durch das Haus, öffnen Sie jede Tür und jedes Fenster, gehen Sie an jedem Melder vorbei und beobachten Sie die Spalte **Letzte Auslösung**: sie zeigt, wie lange es her ist, dass jeder Melder zuletzt ausgelöst hat. Ein Melder, dessen Zeit sich nicht ändert, hat nicht gemeldet.

## <a id="outputs"></a>Signalgeber

Was bei einem Alarm tönt und leuchtet: Sirenen (HmIP-ASIR und ihre Verwandten: Ton, Lichtsignal und Dauer in einem Befehl), Lichter und Schalter. **Signalgeber hinzufügen** listet die Kanäle, die einer sein können. Jeder Befehl, der einen Signalgeber einschaltet, trägt eine Zeitbegrenzung; ein Kanal, der mit seinem Zustand keine Einschaltdauer annimmt – ein Wired-Schalter, ein Rollladen –, wird gezeigt und lässt sich nicht wählen. Ein Signalgeber gehört zu einem Bereich.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/outputs-dark.png"><img alt="Die Signalgeber eines Bereichs" src="../screenshots/de/outputs.png"></picture>

| Typ | Tut |
| --- | --- |
| Sirene | tönt für die Alarmdauer; ihr Licht bleibt an, bis unscharf geschaltet wird, höchstens für die Lichtdauer |
| Licht | an, bis unscharf geschaltet wird, höchstens für die Lichtdauer |
| Schalter | an für die Alarmdauer, wie eine Sirene: nie bei stillem Alarm |

Je Signalgeber wählen Sie die Arten von Alarm, auf die er reagiert, bei einer Sirene ihren Ton und ihr Lichtsignal und ob sie ihre eigenen kurzen Bestätigungstöne beim Scharf- und Unscharfschalten und während der Verzögerungen spielt, bei einem Dimmer seine Helligkeit, und ob er bei stillem Alarm dunkel bleibt.

### <a id="output-test"></a>Testen

**Testen** schaltet einen Signalgeber für fünf Sekunden ein, mit allem, was er kann – eine Sirene mit Ton und Licht. Es geht nur, solange der Bereich unscharf ist und kein Alarm läuft, und jeder Test ist ein Eintrag im Alarmprotokoll.

## <a id="controls"></a>Bedienteile

Die Tasten und Codes, die einen Bereich von der Wand und aus der Hosentasche scharf und unscharf schalten: Tasten von Fernbedienungen, Schlüsselbundfernbedienungen und Wandtastern und die Codes eines Keypads. **Bedienteil hinzufügen** listet die Tasten Ihrer Geräte mit den Namen, die sie im System haben; für jede wählen Sie, was ein Tastendruck tut:

| Ein Tastendruck | Tut |
| --- | --- |
| Vollschutz | schaltet den Bereich im Vollschutz scharf, mit seiner Ausgangsverzögerung |
| Hüllschutz | schaltet den Bereich im Hüllschutz scharf |
| Unscharf | schaltet den Bereich unscharf – in jedem Zustand: während der Ausgangs- und der Eingangsverzögerung und während eines Alarms, dessen Sirenen und Lichter ausgehen |
| Panik | löst einen Panikalarm aus, scharf oder unscharf |

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/controls-dark.png"><img alt="Die Bedienteile eines Bereichs" src="../screenshots/de/controls.png"></picture>

- **Ein Bedienteil funktioniert immer.** Der Schalter des Bereichs für Software, die mit dem System spricht, betrifft es nicht: ein Bereich, den keine Software scharf schalten darf, wird von seinen Tasten trotzdem scharf und unscharf geschaltet.
- **Es zählt der kurze Tastendruck.** Ein langer Tastendruck wiederholt sich, solange die Taste gehalten wird; er bleibt, was er für einen [Panikmelder](#sensor-kinds) ist.
- **Eine Taste ist Bedienteil oder Melder, nicht beides:** eine Taste, die einen Bereich scharf schaltet, kann nicht zugleich Panikmelder sein, weder dieses Bereichs noch eines anderen – ein Tastendruck täte zwei Dinge. Eine solche Wahl wird beim Speichern abgelehnt. Dieselbe Taste kann Bedienteil mehrerer Bereiche sein: ein Tastendruck schaltet dann Haus und Garage scharf.
- **Offene Melder:** eine Taste schaltet nicht über Melder scharf, die nicht in Ordnung sind. Das Scharfschalten wird abgelehnt, und das Alarmprotokoll nennt die Melder – es sei denn, der Schalter [Bedienteile dürfen trotzdem scharf schalten](#area-switches) des Bereichs ist an: dann werden sie ausgeblendet, wie auf der Seite. Eine Sirene mit Bestätigungstönen sagt an der Tür, ob das Scharfschalten angenommen wurde.
- **Das Protokoll nennt die Taste:** jedes Scharf- und Unscharfschalten und jeder Alarm durch ein Bedienteil steht mit dem Namen des Bedienteils im Alarmprotokoll. Die Spalte **Letzte Betätigung** zeigt, wann jede Taste zuletzt gemeldet hat – drücken Sie eine Taste und sehen Sie hin.
- **Was ein Bedienteil über sich selbst meldet** – eine schwache Batterie, dass es nicht erreichbar ist, einen offenen Sabotagekontakt – ist ein Hinweis und ein Eintrag im Protokoll und nie ein Alarm: eine Schlüsselbundfernbedienung verlässt das Haus mit ihrem Besitzer.

Wer eine Taste hat, die unscharf schaltet, kann unscharf schalten: behalten Sie Ihre Fernbedienungen im Blick, und entfernen Sie eine verlorene hier.

### <a id="keypad"></a>Ein Keypad

Das Keypad HmIP-WKP prüft seine Codes selbst; die Alarmanlage sieht nie einen. Es meldet, dass mit einem Code gesperrt oder entsperrt wurde, und welcher seiner bis zu acht Codes es war. **Bedienteil hinzufügen** listet jeden Code eines Keypads; Sie wählen die Stufe, in der sein **Sperren** scharf schaltet, und sein **Entsperren** schaltet unscharf. So kann ein Code im Vollschutz scharf schalten und ein anderer im Hüllschutz, und der Code eines Gastes lässt sich wieder herausnehmen, ohne die anderen zu berühren. Die Codes selbst, und wie oft ein falscher versucht werden darf, stehen in den Geräteeinstellungen des Keypads im System.

## <a id="log"></a>Das Alarmprotokoll

Jedes Scharf- und Unscharfschalten mit dem, der oder das es getan hat, jeder Alarm mit seinem Melder, ausgeblendete Melder, Stummschalten und Bestätigen, Hinweise, wie sie kommen und gehen, fehlgeschlagene Signalgeber, Tests und geänderte Einstellungen – das Neueste zuerst, nach Bereich und danach, worum es in einem Eintrag geht, und als CSV-Datei. Jeder Bereich behält seine neuesten 500 Einträge.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/log-dark.png"><img alt="Das Alarmprotokoll" src="../screenshots/de/log.png"></picture>

## <a id="interface"></a>Programme und andere Software

Die Alarmanlage ist eine Schnittstelle des Systems mit dem Namen **Alarm**, neben den Funkschnittstellen: jeder Bereich ist dort ein Gerät. Was über die API des Systems Geräte liest und schaltet – Programme des Logic-Addons, Node-RED, eine MQTT-Brücke, Home Assistant –, sieht einen Bereich wie jedes andere Gerät, folgt seinen Datenpunkten und schaltet ihn. Einzurichten ist dafür nichts; die Geräte erscheinen mit den Bereichen, unter deren Namen.

Ein Bereich ist das Gerät `area-<Schlüssel>` vom Typ `ALARM-AREA` (der Schlüssel steht in der Adresse der Seite, `#/sensors/<Schlüssel>`; er bleibt, wenn der Bereich umbenannt wird). Seine Datenpunkte liegen auf Kanal 1:

| Datenpunkt | Typ | | Bedeutung |
| --- | --- | --- | --- |
| `STATE` | Liste: `DISARMED`, `ARMING`, `ARMED_PERIMETER`, `ARMED_FULL`, `ENTRY_DELAY`, `TRIGGERED` | lesen | der Zustand des Bereichs: unscharf, Ausgangsverzögerung, Hüllschutz, Vollschutz, Eingangsverzögerung, Alarm. Es sind `disarmed`, `arming`, `armed_home`, `armed_away`, `pending` und `triggered` von Home Assistant, in dieser Reihenfolge |
| `ARM` | Liste: `DISARMED`, `PERIMETER`, `FULL` | schreiben | in einer Stufe scharf schalten oder unscharf schalten; der Name des Eintrags oder seine Nummer |
| `ALARM` | ja/nein | lesen | ein Alarm läuft oder ist vermerkt und nicht bestätigt |
| `ALARM_KIND` | Liste: `NONE`, `INTRUSION`, `TAMPER`, `PANIC`, `HAZARD` | lesen | welcher Art der Alarm ist |
| `ALARM_SENSOR` | Text | lesen | der Name des Melders, der ihn zuerst ausgelöst hat |
| `READY` | ja/nein | lesen | nichts hindert den Bereich daran, im Vollschutz scharf zu schalten |
| `OPEN_SENSORS` | Zahl | lesen | wie viele Melder ihn daran hindern |
| `DELAY` | Sekunden | lesen | die Länge der laufenden Ausgangs- oder Eingangsverzögerung, 0, wenn keine läuft: er ändert sich am Anfang und am Ende einer Verzögerung, nicht dazwischen |
| `SILENCE` | Aktion | schreiben | die Sirene stummschalten |
| `ACKNOWLEDGE` | Aktion | schreiben | den Alarm bestätigen |
| `PANIC` | Aktion | schreiben | einen Panikalarm auslösen |

Was ein Schreiben darf, entscheidet die Alarmanlage, nicht der Absender:

- **Scharf schalten, Unscharf schalten, Stummschalten und Bestätigen werden abgelehnt,** solange der Schalter [Scharf/Unscharf über lite-rpc erlauben](#area-switches) des Bereichs aus ist. Das System sagt der Alarmanlage nicht, welche Software einen Aufruf gemacht hat; der Schalter gilt deshalb für alle: für ein Programm von Ihnen wie für jeden anderen Client, der einen Zugang zum System hat. Bei einem neuen Bereich ist er aus.
- **Auch mit dem Schalter geht Scharfschalten nie über Melder, die nicht in Ordnung sind:** das Schreiben wird mit den Namen der Melder abgelehnt („not ready: Fenster Küche (open)“). `READY` sagt vorher, ob es gelingt. Trotzdem scharf schalten gibt es auf der Seite, und durch ein Bedienteil, wo der Bereich es erlaubt.
- **Ein Panikalarm lässt sich immer auslösen.** Er kann nur einen Alarm auslösen, nie Schutz wegnehmen; und Software, die die Geräte des Systems schalten darf, könnte eine Sirene auch selbst schalten.
- Ein abgelehntes Schreiben antwortet mit einem Fehler, der den Grund nennt, und steht im Alarmprotokoll als „Abgelehnt“. Alles, was auf diesem Weg geschieht, steht im Protokoll als getan durch „Schnittstellen-Client“.
- Über die Schnittstelle lässt sich kein Signalgeber testen und kein Bereich ändern.

Wer überhaupt lesen und schreiben darf, bestimmt das System: ein Zugang, der Geräte lesen darf, sieht die Bereiche, einer, der Geräte bedienen darf, schaltet sie.

### <a id="programs"></a>Fernbedienung, Keypad, Zeitplan

- **Eine Schlüsselbundfernbedienung, ein Wandtaster, ein Keypad:** das sind [Bedienteile](#controls) des Bereichs. Sie brauchen kein Programm und keinen Schalter, und sie funktionieren, auch wenn das Logic-Addon nicht läuft.
- **Ein Zeitplan:** die Alarmanlage hat keinen eigenen. Ein Programm zu einer Uhrzeit schreibt abends `ARM` mit `PERIMETER`; dafür muss der Schalter des Bereichs für lite-rpc an sein. Ist ein Fenster offen, wird das Schreiben abgelehnt, und der Lauf des Programms sagt es – machen Sie `READY` zur Bedingung, oder lassen Sie sich vom Programm benachrichtigen.
- **Was sonst geschehen soll:** ein Licht, das den Zustand zeigt, eine Ansage während der Eingangsverzögerung, eine Nachricht auf Ihr Telefon – Programme mit `STATE` oder `ALARM` als Auslöser.

### <a id="notifications"></a>Benachrichtigungen

Die Alarmanlage sendet selbst keine Nachrichten. Das tut das Addon **Notify** – per Pushover, Telegram, E-Mail und mehr –, und es liest die Datenpunkte eines Bereichs wie die jedes Geräts: eine *Datenpunkt-Regel* in Notify auf einen Datenpunkt des Bereichsgeräts macht die Nachricht. Ist Notify installiert, nennt die Seite Bereiche die Geräte der Bereiche und diese Regeln:

| Eine Nachricht für | Datenpunkt | Bedingung | Priorität | Auch wenn es vorbei ist |
| --- | --- | --- | --- | --- |
| einen Alarm, mit dem Melder, der ihn ausgelöst hat | `ALARM_SENSOR` | ist ungleich nichts (den Wert leer lassen) | hoch | ja: die Nachricht schließt sich, wenn der Alarm bestätigt wird |
| einen Alarm, ohne den Melder | `ALARM` | ist wahr | hoch | ja |
| nur einen Panikalarm | `ALARM_KIND` | ist gleich 3 (1 Einbruch, 2 Sabotage, 4 Gefahr) | hoch | ja |
| scharf oder unscharf geschaltet | `STATE` | ist gleich 3 (Vollschutz), 2 (Hüllschutz) oder 0 (unscharf) | normal | nein |
| ein Fenster blieb offen | `READY` | ist falsch, länger als eine Zeit Ihrer Wahl | normal | ja |

In Notify: eine neue Regel der Art „Datenpunkt“, die Schnittstelle **Alarm**, das Gerät `area-<Schlüssel>` mit seinem Kanal 1, Datenpunkt und Bedingung aus der Tabelle, und die Kanäle, an die die Nachricht geht. Für einen Alarm lassen Sie die Regel die Ruhezeiten übergehen.

Ein nicht erreichbarer Melder und eine schwache Batterie sind Servicemeldungen der Geräte selbst; dafür hat Notify eine eigene Regel. Ohne Notify kann auch ein Programm eine Nachricht senden: mit `ALARM` als Auslöser.

### <a id="from-ccu"></a>Umstieg von einer CCU

Eine CCU hat keine Alarmanlage: dort baut man sie aus einer Systemvariablen („unscharf / intern scharf / extern scharf“) und einer Handvoll Programme. Hier ist der Bereich diese Variable und diese Programme in einem: sein Zustand ist `STATE`, und die Verzögerungen, die zeitbegrenzte Sirene, der Alarmspeicher und das Protokoll sind eingebaut. Programme, die die Variable geschaltet haben, schalten stattdessen `ARM`; Programme, die auf die Variable reagiert haben, reagieren auf `STATE`. Eine von der CCU übernommene Alarmvariable („Alarmzone 1“) bleibt, was sie war, eine Variable; nichts verbindet sie mit einem Bereich.
