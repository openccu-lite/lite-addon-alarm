# Der Zustandsautomat

Jeder Bereich hat einen kleinen Zustandsautomaten. Er nimmt Befehle entgegen, was die Melder und ihre
Geräte melden, und das Vergehen der Zeit; er antwortet mit Befehlen an die Signalgeber, Einträgen im
Alarmprotokoll und dem Zustand, den er hält.

Dies ist keine zertifizierte Alarmanlage. Es gibt keinen Alarm, solange das System oder das Addon
nicht läuft, und Funk lässt sich stören.

## Die Zustände

| Zustand | In der Schnittstelle | Bedeutung |
| --- | --- | --- |
| Unscharf | `DISARMED` | überwacht werden nur die Melder, die immer aktiv sind |
| Ausgangsverzögerung | `ARMING` | scharf, sobald die Verzögerung abgelaufen ist; bis dahin zählen Melder nicht |
| Hüllschutz | `ARMED_PERIMETER` | scharf, anwesend: Türen und Fenster |
| Vollschutz | `ARMED_FULL` | scharf, abwesend: alle Melder |
| Eingangsverzögerung | `ENTRY_DELAY` | Alarm, wenn nicht vor Ablauf unscharf geschaltet wird |
| Alarm | `TRIGGERED` | ein Alarm läuft; angezeigt für die Alarmdauer, stummgeschaltet oder nicht |

Ein Alarm ist kein eigener Modus: Er läuft **neben** der Scharfschaltung. Ein Rauchalarm in einem
unscharfen Bereich zeigt für die Alarmdauer "Alarm", danach ist der Bereich unscharf wie zuvor; ein
Einbruchalarm in einem scharfen Bereich lässt ihn scharf.

## Die drei Befehle, die einen Alarm wegnehmen

- **Unscharf schalten:** Der Bereich ist unscharf, jeder Signalgeber wird gestoppt, ausgeblendete
  Melder werden beim nächsten Mal wieder überwacht. Der Alarm bleibt im Alarmspeicher.
- **Sirene stummschalten:** Jeder Signalgeber wird gestoppt - Ton und Licht. Die Scharfschaltung
  bleibt, der Alarm bleibt im Speicher, und für die Arten dieses Alarms startet kein Signalgeber
  erneut. Ein Alarm anderer Art (Rauch nach einem stummgeschalteten Einbruchalarm) tönt.
- **Bestätigen:** Der Alarmspeicher wird geleert; was noch tönt, wird gestoppt.

Unscharf schalten und Stummschalten senden den Stopp jedes Mal an jeden Signalgeber, ob die
Alarmanlage glaubt, dass etwas an ist, oder nicht.

## Wer was darf

| Befehl | Person auf der Seite | Bedienteil | lite-rpc-Client |
| --- | --- | --- | --- |
| Scharf schalten, unscharf schalten | ja | ja | nur mit `rpc_may_arm` |
| Trotzdem scharf schalten (offene Melder ausblenden) | ja | nur mit `controls_may_bypass` | nie |
| Stummschalten, bestätigen | ja | (ein Bedienteil schaltet unscharf, das schaltet stumm) | nur mit `rpc_may_arm` |
| Panik | ja | ja | ja |
| Einen Signalgeber testen | ja | nein | nein |

Ein Bedienteil ist eine Taste oder der Code eines Keypads, die in der Datei des Bereichs eingetragen
sind: sein Tastendruck ist der Befehl, den sein Eintrag nennt, gegeben vom Gerät. Ein lite-rpc-Client
ist jede Software, die mit dem System spricht – ein Programm, Node-RED, Home Assistant, eine Brücke;
das System sagt nicht, welche, deshalb gilt ein Schalter für alle. Eine Panik wird von jeder Quelle
angenommen: sie kann nur einen Alarm auslösen, nie Schutz wegnehmen.

Ein abgelehnter Befehl steht im Alarmprotokoll, mit dem, der ihn gegeben hat. Dieselbe Ablehnung
noch einmal – dieselbe Quelle, derselbe Grund, dieselben Melder, ein Client, der einen Befehl immer
wieder versucht – wird gezählt, nicht jedes Mal geschrieben: die erste wird sofort geschrieben;
kommt sie weiter, schreibt die erste nach 10 Minuten eine Zeile, die sagt, wie oft sie seitdem kam
(`repeated`, `since`), und die Zeit verdoppelt sich mit jeder solchen Zeile, bis 2 Stunden. Jeder
andere Eintrag des Bereichs – ein Alarm, ein Panikalarm, ein Scharfschalten – schreibt vorher, was
gezählt wurde, und dieselbe Ablehnung danach wird wieder geschrieben. Eine Zählung, die beim Beenden
der Alarmanlage noch nicht geschrieben ist, geht verloren; sonst wird nichts zusammengefasst.

## Die Übergänge

| Von | Ereignis | Nach | Was geschieht |
| --- | --- | --- | --- |
| Unscharf | scharf schalten, bereit | Ausgangsverzögerung, oder sofort scharf bei Verzögerung 0 | Protokoll; Ton der Sirenen für "verzögert scharf" oder "scharf" |
| Unscharf | scharf schalten, nicht bereit | Unscharf | abgelehnt; die blockierenden Melder kommen mit Namen zurück |
| Unscharf | trotzdem scharf schalten | wie bereit | genau die blockierenden Melder sind bis zum Unscharfschalten ausgeblendet; das Protokoll nennt sie |
| Ausgangsverzögerung | die Verzögerung ist abgelaufen | Hüllschutz / Vollschutz | noch offene Melder stehen im Protokoll und werden überwacht, sobald sie geschlossen sind; Ton "scharf" |
| Ausgangsverzögerung | unscharf schalten | Unscharf | |
| scharf | ein überwachter Melder mit Eingangsverzögerung wird aktiv | Eingangsverzögerung | Ton der Sirenen für die Verzögerung |
| scharf | ein überwachter Melder ohne sie wird aktiv | scharf, **Einbruchalarm** | Signalgeber für `intrusion` |
| scharf | Sabotagekontakt am Gerät eines überwachten Melders, oder ein Sabotagemelder | scharf, **Sabotagealarm** | keine Eingangsverzögerung |
| scharf | ein überwachter Melder ist nicht mehr erreichbar | scharf | Warnung und Protokoll; mit `unreachable_is_alarm` ein Sabotagealarm |
| Eingangsverzögerung | unscharf schalten | Unscharf | kein Alarm |
| Eingangsverzögerung | die Verzögerung ist abgelaufen | scharf, **Einbruchalarm** | der Melder, der die Verzögerung gestartet hat, steht als erster im Speicher |
| Eingangsverzögerung | ein Melder ohne Eingangsverzögerung, oder Sabotage | scharf, sofort **Alarm** | |
| jeder | ein Melder, der immer aktiv ist, wird aktiv (Rauch, Wasser, Panik, ein Tresor) | unverändert, **Alarm** | Gefahren-, Panik- oder Einbruchalarm nach der Art des Melders |
| jeder | der Panikbefehl, oder der Tastendruck eines Bedienteils mit der Aktion Panik | unverändert, **Panikalarm** | |
| jeder | der Tastendruck eines Bedienteils, das scharf oder unscharf schaltet | wie der Befehl | das Protokoll nennt das Bedienteil |
| Alarm | die Alarmdauer ist abgelaufen | wie vor dem Alarm | der Ton endet; Lichter bleiben bis zum Unscharfschalten, höchstens für die Lichtdauer |
| Alarm | stummschalten | Alarm, bis die Alarmdauer abgelaufen ist | jeder Signalgeber gestoppt |
| jeder | unscharf schalten | Unscharf | jeder Signalgeber gestoppt; der Speicher bleibt |
| jeder | bestätigen | unverändert | der Speicher wird geleert |
| jeder | Neustart | der gehaltene Zustand | siehe *Ein Neustart* |

Ein Melder wird **überwacht**, wenn der Bereich in einer seiner Stufen scharf ist und der Melder weder
ausgeblendet ist noch wartet. Nicht scharf heißt: unscharf oder in der Ausgangsverzögerung.

## Bereit, ausgeblendet, wartend

Ein Bereich ist für eine Stufe **bereit**, wenn kein Melder blockiert. Ein Melder blockiert, wenn

- seine Schnittstelle nicht verbunden ist, sein Gerät nicht erreichbar ist oder dessen
  Sabotagekontakt offen ist - das gilt für jeden Melder des Bereichs, gleich in welcher Stufe;
- er zur Stufe gehört und offen ist, oder noch kein Wert von ihm bekannt ist (nach einem Start).

Ein Melder mit `may_be_open` blockiert nicht, weil er offen ist, und ein Bewegungsmelder nicht, weil er
noch Bewegung meldet (wer von innen scharf schaltet, steht vor einem). Eine schwache Batterie blockiert
nie; sie ist eine Warnung.

- **Ausgeblendet** ("Trotzdem scharf schalten"): die Melder, die beim Scharfschalten blockiert haben.
  Weder sie noch die Sabotagekontakte ihrer Geräte zählen bis zum nächsten Unscharfschalten.
- **Wartend:** Melder, die in dem Moment nicht in Ordnung waren, in dem der Bereich scharf wurde - ein
  Fenster, das offen sein darf; ein Bewegungsmelder, der noch Bewegung meldet; eine Tür, die am Ende der
  Ausgangsverzögerung noch offen war. Sie
  stehen im Protokoll und werden überwacht, sobald sie in Ordnung sind; dann steht auch das im
  Protokoll.

Ein Bereich wird nie über einen offenen Melder hinweg scharf, ohne ihn im Protokoll zu nennen.

## Alarme

- **Arten:** Einbruch (`intrusion`), Sabotage, Panik, Gefahr. Jeder Signalgeber führt die Arten auf,
  bei denen er reagiert.
- **Der Alarmspeicher** hält das erste Auslösen (Art, Melder, Zeit) und bis zu 32 weitere, bis
  bestätigt wird.
- **Die Alarmdauer** gilt für alles Akustische: den Ton der Sirenen und die Schalter. **Lichter** -
  das optische Signal einer Sirene, Lichter als Signalgeber - bleiben bis zum Unscharfschalten an,
  höchstens für die Lichtdauer.
- **Erneut:** Ist die Alarmdauer abgelaufen, ist der Bereich scharf wie zuvor, und ein neues Auslösen
  tönt wieder - je Alarmart höchstens `alarms_per_arming` Mal zwischen einem Scharfschalten und dem
  Unscharfschalten oder dem Bestätigen. Darüber hinaus gehen Auslösungen ins Protokoll und in den
  Speicher und tönen nicht.
- **Eine andere Art während eines laufenden Alarms** kommt hinzu: Ihre Signalgeber starten, und die
  Alarmdauer zählt von da an.
- **Ein stiller Alarm** - der Schalter des Bereichs oder ein stiller Panikmelder - schaltet nichts
  Akustisches ein. Optische Signale zeigen sich, außer der Signalgeber sagt `not_when_silent`. Ein
  Gefahrenalarm ist nie still. Ein lautes Auslösen derselben Art macht einen stillen Alarm laut.
- **Ein Melder, der aktiv bleibt,** löst seinen Alarm nicht zweimal aus: Es zählt nur das
  Aktivwerden.

## Der Voralarm

- **Nur im Vollschutz:** solange ein Bereich im Vollschutz scharf ist (und während seiner
  Eingangsverzögerung), werden seine `outdoor`-Melder überwacht; im Hüllschutz und unscharf tun sie
  nichts. Sie zählen ab einer Minute nach dem Scharfschalten, oder nach der Ausgangsverzögerung im
  Vollschutz, wenn die länger ist: wer scharf schaltet, geht an ihnen vorbei. Ein Melder, der in
  diesem Moment aktiv ist, zählt, sobald er einmal inaktiv war.
- **Eine Auslösung** – ein Melder, der aktiv wird, ein Webhook, der aufgerufen wird – startet einen
  Voralarm, außer einer läuft oder seine Pause: die Signalgeber mit `prealarm` gehen für
  `prealarm.duration` an (nie länger als die Lichtdauer). Ein Licht und das Lichtsignal einer Sirene
  zeigen sich; ein Schalter und ein Player sind an; **eine Sirene tönt dabei nie.** Weitere
  Auslösungen verlängern ihn nicht. Danach `prealarm.cooldown`, in der kein neuer beginnt.
- **Ein Webhook** hat keinen eigenen Zustand: ein Aufruf hält ihn eine Minute lang aktiv; Aufrufe in
  dieser Minute halten ihn länger und sind keine neue Auslösung.
- **Eskalation**, mit `prealarm.escalate`: ein zweiter, anderer Außenmelder, der innerhalb von
  `prealarm.window` nach einem anderen aktiv wird, oder ein Melder, der `prealarm.sustain` lang ohne
  Unterbrechung aktiv ist, löst einen gewöhnlichen Einbruchalarm (`intrusion`) mit dem Namen des
  Melders aus; was dafür gezählt wurde, zählt nicht noch einmal. Ohne `prealarm.escalate` löst ein
  Außenmelder nie einen Alarm aus, und Sabotagekontakt und Erreichbarkeit seines Geräts sind nur
  Warnungen.
- **Was ihn beendet:** seine Zeit; Unscharfschalten; „Sirene stummschalten“, das seine Signalgeber
  stoppt. Ein Alarm übernimmt die Signalgeber mit seinen eigenen Zeiten; endet die Zeit des
  Voralarms während eines Alarms, hört nichts vom Alarm auf.
- Ein Neustart setzt einen laufenden Voralarm für die übrige Zeit fort, so wie einen Alarm.

## Zeit

- Jeder Befehl, der einen Signalgeber einschaltet, trägt eine Zeitbegrenzung: Das Gerät ist von selbst
  aus, wenn das System nicht da ist, um es auszuschalten. Nie wird ein Ton für länger als die
  Alarmdauer befohlen (höchstens 10 Minuten), nie ein Licht für länger als die Lichtdauer (höchstens
  60 Minuten).
- Verzögerungen und Dauern werden als Zeitpunkte gehalten. Sie laufen am Timer des Systems; die Uhr
  zurückzustellen verlängert eine laufende Verzögerung also nicht.
- Ein Zeitpunkt, der weiter in der Zukunft liegt als seine ganze Dauer (die Uhr ging falsch, als er
  gehalten wurde), wird auf diese Dauer gekürzt.

## Ein Neustart

Der Zustand wird bei jeder Änderung geschrieben, bevor die Signalgeber angesprochen werden. Nach einem
Neustart - einem Update, einem Stromausfall - ist jeder Bereich, wo er war:

- eine Verzögerung läuft bis zu ihrem Ende weiter; eine, deren Ende verstrichen ist, während das
  System aus war, endet beim Start: Die Ausgangsverzögerung schaltet scharf, die Eingangsverzögerung
  löst den Alarm aus;
- die Signalgeber eines laufenden Alarms werden erneut angesprochen, für die Zeit, die übrig ist;
  einer, dessen Zeit verstrichen ist, wird gestoppt. Nichts wird je für seine ganze Zeit neu
  gestartet;
- jedem Signalgeber wird einmal gesagt, was er tun soll - der Stopp, wo nichts läuft;
- Melder haben keinen Wert, bis die Geräteschicht sie gelesen hat: Bis dahin kann nichts neu scharf
  werden, und ein Melder eines scharfen Bereichs, der offen ist, wenn sein Wert eintrifft, zählt -
  außer er war schon vor dem Neustart offen und gezählt.

## Was gehalten wird

Neben den Dateien der Bereiche, in `/usr/local/etc/config/addons/alarm/state/`:

- `<key>.state` und `<key>.state.1`: der Zustand des Bereichs in zwei Generationen. Ein Schreiben geht
  in eine neue Datei, wird auf den Datenträger gebracht und ersetzt die alte, die als Generation davor
  bleibt; auch das Verzeichnis wird auf den Datenträger gebracht. Ein Stromausfall in jedem Moment
  lässt einen ganzen Zustand zurück: den neuesten oder den davor. Jede Datei trägt eine Prüfsumme;
  eine Datei, deren Prüfsumme nicht stimmt, wird nicht verwendet. Lässt sich keine lesen, startet der
  Bereich unscharf und sagt das auf der Seite und im Protokoll.
- `<key>.log`: das Alarmprotokoll, die neuesten 500 Einträge, ein JSON-Objekt je Zeile.

Zuerst wird das Alarmprotokoll geschrieben, dann der Zustand, dann werden die Signalgeber
angesprochen.

## Das Alarmprotokoll

| Ereignis | Bedeutung |
| --- | --- |
| `exit_delay`, `armed`, `disarmed` | Scharf- und Unscharfschalten, mit dem, der es getan hat |
| `refused` | ein abgelehnter Befehl, mit dem, der ihn gegeben hat, und dem Grund; mit `repeated`, wie oft dieselbe Ablehnung seit `since` wieder kam |
| `bypassed`, `waiting`, `watched` | beim Scharfschalten ausgeblendete Melder, wartende Melder, wieder überwachte Melder |
| `entry_delay` | die Eingangsverzögerung hat begonnen, mit dem Melder |
| `alarm`, `alarm_more`, `alarm_not_sounded` | ein Alarm, der die Signalgeber gestartet hat; ein weiteres Auslösen eines laufenden Alarms; ein Auslösen über `alarms_per_arming` hinaus |
| `alarm_duration_over`, `light_duration_over` | Ton und Lichter sind nach ihrer Zeit zu Ende |
| `silenced`, `acknowledged` | mit dem, der es getan hat |
| `tamper`, `tamper_end`, `unreachable`, `reachable`, `low_battery`, `battery_ok` | was Geräte melden |
| `interface_down`, `interface_up` | eine Schnittstelle, die der Bereich verwendet |
| `output_failed`, `output_ok` | ein Befehl an einen Signalgeber ist fehlgeschlagen; der Signalgeber antwortet wieder |
| `output_test` | jemand hat einen Signalgeber auf der Seite getestet: fünf Sekunden an, nur solange der Bereich unscharf ist und kein Alarm läuft |
| `resumed`, `state_lost` | ein Start; ein Start ohne lesbaren Zustand |
| `config_changed` | die Datei des Bereichs hat sich geändert, mit dem, der sie auf der Seite geändert hat |
| `prealarm` | ein Voralarm hat begonnen, mit dem Außenmelder |
| `prealarm_over` | die Zeit des Voralarms ist vorbei |
| `prealarm_escalated` | die Außenmelder wurden zum Einbruchalarm, mit dem Melder und dem Grund: ein zweiter Außenmelder im Zeitfenster, oder einer so lange aktiv wie angegeben |
