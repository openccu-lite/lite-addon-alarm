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

## <a id="howto"></a>Die ersten Schritte

Ein Haus mit Bewegungsmeldern drinnen und in der Garage, Kontakten an Haustür, Fenstern und
Garagentor, einem Bewegungsmelder draußen – und als Alarm zunächst eine Nachricht aufs Telefon statt
einer Sirene. Jeder Schritt nennt den Abschnitt mit den Einzelheiten.

1. **Ein Bereich.** Unter **Bereiche**, **Neuer Bereich**: „Haus“. Die Zeiten können bleiben, wie
   sie sind (Ausgangsverzögerung 30 Sekunden im Vollschutz, Eingangsverzögerung 30 Sekunden). Wird
   die Garage für sich scharf geschaltet, ein zweiter Bereich „Garage“ – sonst kommen die Melder der
   Garage in „Haus“. Siehe [Bereiche](#areas).
2. **Bewegungsmelder drinnen.** Unter **Melder**, **Melder hinzufügen**, den Melder aus der Liste
   Ihrer Geräte wählen. Vorgeschlagen wird die Art **Bewegung** nur im **Vollschutz**: ein
   Bewegungsmelder ist für die Zeit, in der niemand zu Hause ist. Ebenso der Melder der Garage, in
   ihrem Bereich. Siehe [Melder](#sensors).
3. **Tür- und Fensterkontakte.** Die Kontakte der Fenster und des Garagentors hinzufügen: Art
   **Fenster** oder **Tür**, überwacht im **Hüllschutz** und **Vollschutz**. Bei der Haustür, durch
   die Sie hereinkommen, zusätzlich **Mit Eingangsverzögerung**: ihr Öffnen startet die
   Eingangsverzögerung, Zeit genug zum Unscharfschalten. Ein Fenster, das gekippt bleiben darf,
   bekommt **Darf beim Scharfschalten offen sein**.
4. **Draußen.** Den Bewegungsmelder draußen hinzufügen und die Art **Außen (Voralarm)** wählen.
   Solange das Haus im Vollschutz scharf ist, schaltet er die Signalgeber mit „bei Voralarm“ ein –
   ein Licht drinnen, später vielleicht eine Ansage. Eine Kamera, die eine Adresse aufruft, kommt
   mit **Kamera (Webhook) hinzufügen** dazu. Siehe [Der Voralarm](#prealarm).
5. **Eine Nachricht als Alarm.** Noch keine Sirene: das Addon **Notify** installieren und dort
   einen Kanal anlegen, dann bietet die Seite Bereiche die Regeln fertig an – für den Anfang „ein
   Alarm, mit seiner Art und dem Melder, der ihn ausgelöst hat“ und, für draußen, „ein Voralarm“.
   **In Notify einrichten** öffnet die Regel dort ausgefüllt; nur noch die Kanäle wählen und
   speichern. Siehe [Benachrichtigungen](#notifications).
6. **Ausprobieren.** Unter **Melder** durch das Haus gehen: jede Tür und jedes Fenster öffnen, an
   jedem Melder vorbeigehen und **Letzte Auslösung** beobachten (der Gehtest). Dann in der Übersicht
   **Vollschutz** scharf schalten, die Ausgangsverzögerung abwarten, die Haustür öffnen und die
   Eingangsverzögerung ablaufen lassen: der Alarm, und die Nachricht auf dem Telefon. **Unscharf**
   schalten, dann den Alarmspeicher **bestätigen**.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/notify-dark.png"><img alt="Die fertigen Regeln für Notify auf der Seite Bereiche" src="../screenshots/de/notify.png"></picture>

Eine Sirene, ein Licht oder ein MP3-Player kommt unter **Signalgeber** dazu, wenn Sie einen möchten;
**Testen** probiert ihn fünf Sekunden lang aus.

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

Während eines Alarms ist die Tafel rot und nennt die Art des Alarms (Einbruch, Sabotage, Panik, Gefahr), den Melder, der zuerst ausgelöst hat, und die Zeit. **Sirene stummschalten** stoppt Ton und Licht sofort, mit einem Tippen und ohne Rückfrage; der Bereich bleibt scharf und der Alarm vermerkt. Es steht nur da, solange ein Signalgeber tönt oder leuchtet; sonst hat die Tafel **Bestätigen** allein. **Unscharf** stoppt ebenfalls alles.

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
| Außen (Voralarm) | einen [Voralarm](#prealarm); einen Alarm nur, wo der Bereich eskaliert | solange der Bereich im Vollschutz scharf ist |

### <a id="sensor-switches"></a>Optionen

- **Mit Eingangsverzögerung:** eine Auslösung startet die Eingangsverzögerung statt des Alarms – für die Tür, durch die Sie hereinkommen.
- **Immer aktiv:** auch überwacht, solange der Bereich unscharf ist – ein Tresor, eine Kellertür.
- **Darf beim Scharfschalten offen sein:** hält den Bereich nicht vom Scharfschalten ab, solange er offen ist, und wird überwacht, sobald er schließt – ein gekipptes Badfenster.
- **Still:** der Alarm dieses Panikmelders bleibt ohne Ton.
- **Aktive Werte:** die Werte des Datenpunkts, die als ausgelöst zählen. Leer heißt „true und jede Zahl außer 0“.

### <a id="walk-test"></a>Der Gehtest

Gehen Sie durch das Haus, öffnen Sie jede Tür und jedes Fenster, gehen Sie an jedem Melder vorbei und beobachten Sie die Spalte **Letzte Auslösung**: sie zeigt, wie lange es her ist, dass jeder Melder zuletzt ausgelöst hat. Ein Melder, dessen Zeit sich nicht ändert, hat nicht gemeldet. Ein Melder, der schon aktiv ist, wenn das System ihn zum ersten Mal liest – ein offen gelassenes Fenster –, zeigt keine Zeit, bis er sich schließt und wieder öffnet.

## <a id="outputs"></a>Signalgeber

Was bei einem Alarm tönt und leuchtet: Sirenen (HmIP-ASIR und ihre Verwandten: Ton, Lichtsignal und Dauer in einem Befehl), Lichter und Schalter. **Signalgeber hinzufügen** listet die Kanäle, die einer sein können. Jeder Befehl, der einen Signalgeber einschaltet, trägt eine Zeitbegrenzung; ein Kanal, der mit seinem Zustand keine Einschaltdauer annimmt – ein Wired-Schalter, ein Rollladen –, wird gezeigt und lässt sich nicht wählen. Ein Signalgeber gehört zu einem Bereich.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/outputs-dark.png"><img alt="Die Signalgeber eines Bereichs" src="../screenshots/de/outputs.png"></picture>

| Typ | Tut |
| --- | --- |
| Sirene | tönt für die Alarmdauer; ihr Licht bleibt an, bis unscharf geschaltet wird, höchstens für die Lichtdauer |
| Licht | an, bis unscharf geschaltet wird, höchstens für die Lichtdauer |
| Schalter | an für die Alarmdauer, wie eine Sirene: nie bei stillem Alarm |
| MP3-Player | spielt seine Klangdatei für die Alarmdauer oder seine eigene kürzere Dauer: nie bei stillem Alarm |

Je Signalgeber wählen Sie die Arten von Alarm, auf die er reagiert, ob er auch bei einem [Voralarm](#prealarm) an ist, bei einer Sirene ihren Ton und ihr Lichtsignal und ob sie ihre eigenen kurzen Bestätigungstöne beim Scharf- und Unscharfschalten und während der Verzögerungen spielt, bei einem Dimmer seine Helligkeit, und ob er bei stillem Alarm dunkel bleibt.

### <a id="player"></a>Ein MP3-Player

Der HmIP-MP3P spielt eine Klangdatei von seiner Speicherkarte: einen Sirenenton, einen Gong, eine Ansage („Dieses Haus ist durch eine Alarmanlage gesichert“). Je Player wählen Sie die **Klangdatei** nach ihrer Nummer auf der Karte (1 ist die erste Datei, 0 der eigene Klang des Players), die **Lautstärke** und, wenn Sie möchten, eine eigene **Dauer**, die kürzer ist als die Alarmdauer – so spielt eine Ansage ein- oder ein paarmal statt drei Minuten lang. Ohne sie spielt er für die Alarmdauer.

Er zählt als akustisch, wie ein Schalter: nie bei stillem Alarm, und bei einem Voralarm nur, wo der Voralarm nicht länger ist als die Alarmdauer. Wie jeder Signalgeber wird er mit Zeitbegrenzung eingeschaltet: Klang, Lautstärke und die Dauer in Sekunden gehen in einem Befehl hinaus, und der Klang wird höchstens vierzehnmal wiederholt, nie endlos – so endet er auch, falls der Player am Ende der Dauer nicht aufhören sollte. Sein Stopp ist die Lautstärke 0 für eine Sekunde. Der Leuchtring des Players ist kein Signalgeber.

### <a id="output-test"></a>Testen

**Testen** schaltet einen Signalgeber für fünf Sekunden ein, mit allem, was er kann – eine Sirene mit Ton und Licht. Es geht nur, solange der Bereich unscharf ist und kein Alarm läuft, und jeder Test ist ein Eintrag im Alarmprotokoll.

## <a id="prealarm"></a>Der Voralarm

Ist niemand zu Hause, ist jemand im Garten oder an der Einfahrt eine Reaktion wert, bevor er drinnen ist: der Voralarm. Solange ein Bereich **im Vollschutz scharf** ist, schalten seine Außenmelder – Bewegungsmelder draußen und Kameras, die einen [Webhook](#webhooks) aufrufen – die Signalgeber ein, die **bei Voralarm** haben: Licht drinnen, einen Gong, eine Ansage auf einem MP3-Player. Eine Sirene tönt bei einem Voralarm nie; eine Sirene, die dafür eingetragen ist, zeigt nur ihr Lichtsignal.

- **Wann er zählt:** nur im Vollschutz, und ab einer Minute nach dem Scharfschalten (oder nach der Ausgangsverzögerung, wenn die länger ist) – wer scharf schaltet, geht an den Außenmeldern vorbei. Im Hüllschutz und unscharf tut ein Außenmelder nichts; die Spalte **Letzte Auslösung** zeigt ihn trotzdem, für den Gehtest.
- **Wie lange:** die Signalgeber sind für die **Dauer des Voralarms** an (5 Minuten, wenn nichts anderes eingestellt ist, nie länger als die Lichtdauer). Weitere Auslösungen verlängern ihn nicht; danach eine **Pause** (5 Minuten), in der kein neuer Voralarm beginnt. Ein Schalter oder MP3-Player tönt nicht länger als die Alarmdauer; ist einer von ihnen für den Voralarm eingetragen, darf dessen Dauer nicht länger sein.
- **Was ihn beendet:** Unscharfschalten und „Sirene stummschalten“. Ein Alarm übernimmt die Signalgeber mit seinen eigenen Zeiten.
- **Die Übersicht** zeigt einen laufenden Voralarm an der Stelle des Alarms mit dem Melder und bis wann; das Protokoll hat „Voralarm“, „Der Voralarm ist vorbei“ und, mit Eskalation, „Der Voralarm wird zum Alarm“. Der Datenpunkt `PREALARM` des Geräts des Bereichs ist währenddessen wahr, für eine [Benachrichtigung](#notifications).
- Tür-, Fenster- und Bewegungsmelder drinnen lösen im Vollschutz weiter den gewöhnlichen Einbruchalarm aus; der Voralarm steht daneben, nicht an seiner Stelle.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/prealarm-dark.png"><img alt="Ein Voralarm in der Übersicht" src="../screenshots/de/prealarm.png"></picture>

**Eskalation** (aus, wenn nichts anderes eingestellt ist): mit **Wird zum Alarm mit Sirene** lösen zwei verschiedene Außenmelder innerhalb des **Zeitfensters** (2 Minuten) oder ein Melder, der die angegebene Zeit lang aktiv bleibt (3 Minuten; 0: nie), einen gewöhnlichen Einbruchalarm mit Sirene aus. Kommen Sie mit Eskalation nach Hause, schalten Sie unscharf, bevor Sie an zwei Kameras vorbeigehen – mit Fernbedienung oder Keypad an der Tür, oder auf dem Telefon.

### <a id="webhooks"></a>Kameras (Webhooks)

Viele Kameras und Videorekorder können eine Adresse aufrufen, wenn sie jemanden sehen: Reolink, UniFi Protect (sein Alarm Manager), Synology Surveillance Station (Aktionsregeln) und andere. Frigate hat keinen solchen Aufruf; es sendet seine Ereignisse über MQTT, und ein Flow (etwa in Node-RED) ruft die Adresse auf. **Kamera (Webhook) hinzufügen** auf der Seite der Melder macht einen Melder für eine Kamera mit einer eigenen Adresse:

`https://<Ihr System>/hooks/alarm/<Token>`

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/de/camera-dark.png"><img alt="Der Webhook-Melder einer Kamera" src="../screenshots/de/camera.png"></picture>

- **Die Adresse liegt außerhalb der Anmeldung des Systems**, denn eine Kamera kann sich nicht anmelden. **Das Token ist der Schlüssel:** 40 zufällige Zeichen, in Ihrem Browser erzeugt; wer die Adresse kennt, kann an diesem Melder Bewegung melden – einen Voralarm, solange der Bereich im Vollschutz scharf ist, mit Eskalation vielleicht einen Alarm, sonst nichts. Behandeln Sie es wie ein Passwort und geben Sie es nur der Kamera.
- **Neues Token** erzeugt ein anderes; die alte Adresse gilt nicht mehr, sobald der Melder gespeichert ist, und die Kamera braucht die neue.
- **Nur von diesen Adressen:** eine Liste von Adressen und Adressbereichen (`192.168.1.20`, `192.168.30.0/24`, auch IPv6), von denen die Kamera aufruft. Ein Aufruf von einer anderen Adresse wird abgewiesen (403) und im Log des Dienstes vermerkt. Es lohnt sich: die Adresse gilt dann nur für diese Kamera, auch wenn das Token bekannt würde. Die Adresse ist die, die der Webserver des Systems sah.
- Jeder Aufruf bedeutet „Bewegung jetzt“: GET, POST oder PUT, mit beliebigem Inhalt, den die Kamera sendet. Ein Aufruf zählt eine Minute lang als Bewegung; Aufrufe in dieser Minute halten ihn aktiv, und mehr als ein Aufruf pro Sekunde wird beantwortet, aber nicht noch einmal gezählt. Aufrufe und Abweisungen werden im Log des Dienstes vermerkt, dieselbe Zeile höchstens einmal pro Minute.
- Nur ein Administrator sieht das Token auf der Seite; es steht in der Datei des Bereichs.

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
- **HmIP-Tasten wird gesagt, dass sie verwendet werden:** eine Taste einer HmIP-Fernbedienung oder eines Wandtasters meldet ihre Tastendrücke nur, solange dem System gesagt wurde, dass sie verwendet wird; die Alarmanlage sagt es für jede Taste, die sie verwendet (wie, steht im Dokument „Die Geräte“).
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
| `ARM_LEVEL` | Liste: `NONE`, `PERIMETER`, `FULL` | lesen | die Stufe, die während der Ausgangsverzögerung scharf geschaltet wird (`STATE` `ARMING` sagt nicht, welche), danach die scharfe Stufe - auch während einer Eingangsverzögerung und eines Alarms - und `NONE`, wenn unscharf; die Nummern sind die von `ARM` |
| `ALARM` | ja/nein | lesen | ein Alarm läuft oder ist vermerkt und nicht bestätigt |
| `ALARM_KIND` | Liste: `NONE`, `INTRUSION`, `TAMPER`, `PANIC`, `HAZARD` | lesen | welcher Art der Alarm ist |
| `ALARM_SENSOR` | Text | lesen | der Name des Melders, der ihn zuerst ausgelöst hat |
| `READY` | ja/nein | lesen | nichts hindert den Bereich daran, im Vollschutz scharf zu schalten |
| `OPEN_SENSORS` | Zahl | lesen | wie viele Melder ihn daran hindern |
| `DELAY` | Sekunden | lesen | die Länge der laufenden Ausgangs- oder Eingangsverzögerung, 0, wenn keine läuft: er ändert sich am Anfang und am Ende einer Verzögerung, nicht dazwischen |
| `PREALARM` | ja/nein | lesen | ein [Voralarm](#prealarm) läuft: seine Signalgeber sind an |
| `SILENCE` | Aktion | schreiben | die Sirene stummschalten |
| `ACKNOWLEDGE` | Aktion | schreiben | den Alarm bestätigen |
| `PANIC` | Aktion | schreiben | einen Panikalarm auslösen |

Was ein Schreiben darf, entscheidet die Alarmanlage, nicht der Absender:

- **Scharf schalten, Unscharf schalten, Stummschalten und Bestätigen werden abgelehnt,** solange der Schalter [Scharf/Unscharf über lite-rpc erlauben](#area-switches) des Bereichs aus ist. Das System sagt der Alarmanlage nicht, welche Software einen Aufruf gemacht hat; der Schalter gilt deshalb für alle: für ein Programm von Ihnen wie für jeden anderen Client, der einen Zugang zum System hat. Bei einem neuen Bereich ist er aus.
- **Auch mit dem Schalter geht Scharfschalten nie über Melder, die nicht in Ordnung sind:** das Schreiben wird mit den Namen der Melder abgelehnt („not ready: Fenster Küche (open)“). `READY` sagt vorher, ob es gelingt. Trotzdem scharf schalten gibt es auf der Seite, und durch ein Bedienteil, wo der Bereich es erlaubt.
- **Ein Panikalarm lässt sich immer auslösen.** Er kann nur einen Alarm auslösen, nie Schutz wegnehmen; und Software, die die Geräte des Systems schalten darf, könnte eine Sirene auch selbst schalten.
- Ein abgelehntes Schreiben antwortet mit einem Fehler, der den Grund nennt, und steht im Alarmprotokoll als „Abgelehnt“. Ein Client, der es immer wieder versucht, füllt das Protokoll nicht: die erste Ablehnung wird geschrieben, dann ab und zu eine Zeile, die sagt, wie oft sie kam ([„Wer was darf“](zustandsautomat.md#wer-was-darf) nennt die Zeiten). Alles, was auf diesem Weg geschieht, steht im Protokoll als getan durch „Schnittstellen-Client“.
- Über die Schnittstelle lässt sich kein Signalgeber testen und kein Bereich ändern.

Wer überhaupt lesen und schreiben darf, bestimmt das System: ein Zugang, der Geräte lesen darf, sieht die Bereiche, einer, der Geräte bedienen darf, schaltet sie.

### <a id="programs"></a>Fernbedienung, Keypad, Zeitplan

- **Eine Schlüsselbundfernbedienung, ein Wandtaster, ein Keypad:** das sind [Bedienteile](#controls) des Bereichs. Sie brauchen kein Programm und keinen Schalter, und sie funktionieren, auch wenn das Logic-Addon nicht läuft.
- **Ein Zeitplan:** die Alarmanlage hat keinen eigenen. Ein Programm zu einer Uhrzeit schreibt abends `ARM` mit `PERIMETER`; dafür muss der Schalter des Bereichs für lite-rpc an sein. Ist ein Fenster offen, wird das Schreiben abgelehnt, und der Lauf des Programms sagt es – machen Sie `READY` zur Bedingung, oder lassen Sie sich vom Programm benachrichtigen.
- **Was sonst geschehen soll:** ein Licht, das den Zustand zeigt, eine Ansage während der Eingangsverzögerung, eine Nachricht auf Ihr Telefon – Programme mit `STATE` oder `ALARM` als Auslöser.

### <a id="notifications"></a>Benachrichtigungen

Die Alarmanlage sendet selbst keine Nachrichten. Das tut das Addon **Notify** – per Pushover, Telegram, E-Mail und mehr –, und es liest die Datenpunkte eines Bereichs wie die jedes Geräts: eine *Datenpunkt-Regel* in Notify auf einen Datenpunkt des Bereichsgeräts macht die Nachricht.

Ist Notify installiert, bietet die Seite Bereiche diese Regeln fertig an. **In Notify einrichten** öffnet in Notify das Formular der Regel, ausgefüllt mit Datenpunkt, Bedingung, Text, Priorität und Namen; dort wählen Sie nur noch die Kanäle, an die die Nachricht geht, und speichern. Gibt es mehrere Bereiche, wählen Sie über der Liste, für welchen die Regeln sind. Die Schaltflächen brauchen Notify 0.2.0 oder neuer; ein älteres nennt die Seite und bittet um das Update.

| Eine Nachricht für | Datenpunkt | Bedingung | Die Nachricht sagt | Priorität | Auch wenn es vorbei ist |
| --- | --- | --- | --- | --- | --- |
| einen Alarm, mit seiner Art und dem Melder, der ihn ausgelöst hat | `ALARM` | ist wahr | „Einbruch: Haustür“ – die Art aus `ALARM_KIND`, der Melder aus `ALARM_SENSOR` | hoch, auch in den Ruhezeiten | ja: die Nachricht schließt sich, wenn der Alarm bestätigt wird |
| nur einen Panikalarm | `ALARM_KIND` | ist gleich `PANIC` | „Panik: Paniktaste“ | hoch, auch in den Ruhezeiten | ja |
| nur einen Sabotagealarm | `ALARM_KIND` | ist gleich `TAMPER` | „Sabotage: Fenster Bad“ | hoch, auch in den Ruhezeiten | ja |
| scharf oder unscharf geschaltet (drei Regeln) | `STATE` | ist gleich `ARMED_FULL`, `ARMED_PERIMETER` oder `DISARMED` | „Scharf geschaltet: Vollschutz“, „Scharf geschaltet: Hüllschutz“, „Unscharf“ | normal | nein |
| ein Fenster blieb offen | `READY` | ist falsch seit zehn Minuten (die Zeit lässt sich in Notify ändern) | „Nicht bereit: 2 Melder offen“ – die Zahl aus `OPEN_SENSORS` | normal | ja |
| ein Voralarm: jemand draußen, während niemand zu Hause ist | `PREALARM` | ist wahr | „Voralarm“ | normal | ja |

Jede dieser Regeln meldet jedes Mal – ein Alarm fünf Minuten nach dem letzten ist ein Alarm –, und ihre Nachricht führt zur Alarmanlage in der Oberfläche des Systems, wenn in Notifys Einstellungen die Adresse des Systems steht. „Nur ein Panikalarm“ und „nur ein Sabotagealarm“ sind für Kanäle gedacht, die nicht jeden Alarm bekommen sollen; zusammen mit der ersten Regel an denselben Kanal käme die Nachricht doppelt. Nach einem Alarm, der abgelaufen oder bestätigt ist, während der Bereich scharf bleibt, meldet die Regel für „scharf geschaltet“ den Zustand noch einmal.

Von Hand geht es ebenso: in Notify eine neue Regel der Art „Datenpunkt“, die Schnittstelle **Alarm**, das Gerät `area-<Schlüssel>` mit seinem Kanal 1, Datenpunkt und Bedingung aus der Tabelle, und die Kanäle.

Ein nicht erreichbarer Melder und eine schwache Batterie sind Servicemeldungen der Geräte selbst; dafür hat Notify eine eigene Regel. Ohne Notify kann auch ein Programm eine Nachricht senden: mit `ALARM` als Auslöser.

### <a id="from-ccu"></a>Umstieg von einer CCU

Eine CCU hat keine Alarmanlage: dort baut man sie aus einer Systemvariablen („unscharf / intern scharf / extern scharf“) und einer Handvoll Programme. Hier ist der Bereich diese Variable und diese Programme in einem: sein Zustand ist `STATE`, und die Verzögerungen, die zeitbegrenzte Sirene, der Alarmspeicher und das Protokoll sind eingebaut. Programme, die die Variable geschaltet haben, schalten stattdessen `ARM`; Programme, die auf die Variable reagiert haben, reagieren auf `STATE`. Eine von der CCU übernommene Alarmvariable („Alarmzone 1“) bleibt, was sie war, eine Variable; nichts verbindet sie mit einem Bereich.
