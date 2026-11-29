# lite-addon-alarm

Eine Alarmanlage für [openccu-lite](https://github.com/openccu-lite/openccu-lite) als Addon:
Bereiche, Hüllschutz und Vollschutz, Eingangs- und Ausgangsverzögerung, Sirenen und Lichter mit
Zeitbegrenzung, Alarmspeicher und Alarmprotokoll.

[English](README.en.md)

**In Entwicklung.** Vorabversionen (`1.0.0-dev.N`) stehen auf der
[Release-Seite](https://github.com/openccu-lite/lite-addon-alarm/releases) und, als Vorabversionen
gekennzeichnet, im Addon-Katalog von openccu-lite: getestet gegen simulierte Geräte und auf einem
Laborsystem, noch nicht in einem Haus. Was sich geändert hat, steht im [Changelog](CHANGELOG.md).

![Die Übersicht](docs/screenshots/de/dashboard.png)

## Was es ist und was nicht

- Ein Bereich ist ein Teil des Hauses, der als Ganzes scharf und unscharf geschaltet wird. Ein System
  hat bis zu 8 Bereiche.
- Zwei Stufen: **Hüllschutz** (anwesend - Türen und Fenster) und **Vollschutz** (abwesend - alle
  Melder).
- Melder: Tür, Fenster, Bewegung, Sabotage, Gefahr (Rauch, Wasser), Panik.
- Voralarm: im Vollschutz schalten Außenmelder und Kameras (über einen Webhook) Licht, einen Gong oder
  eine Ansage ein, bevor jemand drinnen ist - nie eine Sirene; auf Wunsch wird er bei zwei Meldern zum
  Alarm. Die Adresse des Webhooks liegt außerhalb der Anmeldung: das Token darin ist der Schlüssel.
- Bedienteile: Tasten von Fernbedienungen und Wandtastern und die Codes eines Keypads schalten
  einen Bereich scharf und unscharf - immer, ohne Programm. Software, die mit dem System spricht
  (Programme, Node-RED, Home Assistant, MQTT), nur, wo ein Schalter des Bereichs es erlaubt.
- Signalgeber: Sirene, Licht, Schalter, MP3-Player. Jeder wird mit einer Zeitbegrenzung eingeschaltet; eine
  Sirene lässt sich immer stummschalten.
- Ein Neustart oder ein Stromausfall ändert nichts am Zustand eines Bereichs.

Dies ist **keine zertifizierte Alarmanlage**. Es gibt keinen Alarm, solange das System oder das Addon
nicht läuft, und Funk lässt sich stören.

## Dokumente

- [Das Handbuch](docs/de/handbuch.md): Übersicht, Bereiche, Melder, Signalgeber, Bedienteile und Alarmprotokoll,
  wie die ?-Symbole der Seite es öffnen
- [Das Dateiformat](docs/de/dateiformat.md)
- [Der Zustandsautomat](docs/de/zustandsautomat.md)
- [Die Geräte](docs/de/geraete.md): welche Melder, Bedienteile und Signalgeber, was an sie gesendet wird,
  Zeitbegrenzungen

## Entwicklung

Go, statische Binärdateien ohne cgo für `aarch64`, `x86_64` und `armv7l`.

| Befehl | Tut |
| --- | --- |
| `scripts/lint.sh` | `go mod tidy`, `gofmt`, `go vet`, `staticcheck`, `exhaustive` |
| `scripts/coverage.sh` | die Tests mit Abdeckung; die Untergrenzen stehen in `scripts/coverage-floor` und `scripts/coverage-floor-engine` |
| `go test -race ./...` | die Tests mit dem Race-Detektor |
| `scripts/fuzz.sh 5m` | jedes Fuzz-Ziel für die angegebene Zeit |
| `scripts/build.sh` | die Pakete in `dist/`, mit der Seite |
| `npm run check`, `npm run coverage` in `ui/` | die Seite: svelte-check, die Unit-Tests mit Abdeckung |
| `npx playwright test` in `ui/` | die Seite im Browser gegen den Daemon auf dem simulierten System |
| `scripts/dev-serve.sh` | der Daemon gegen das simulierte System, für die Arbeit an der Seite |
| `scripts/screenshots.sh` | die Bilder des Handbuchs |

Die Tests des Zustandsautomaten: jede Kombination aus Zustand und Ereignis in jeder Einstellung, die
etwas ändert (`internal/engine/matrix_test.go`, mit `testdata/matrix.golden` zum Nachlesen); die
Eigenschaften "keine Sirene ohne Zeitbegrenzung", "Stummschalten geht immer", "ein Neustart setzt in
jedem Zustand richtig fort", "nie scharf über einen ungenannten offenen Melder", "lite-rpc ändert
ohne den Schalter nichts" und "ein Bedienteil funktioniert immer" auf Zufallsläufen; ein Stromausfall an jeder einzelnen Operation des
Schreibens der Zustandsdatei; `kill -9` auf einen schreibenden Prozess; Fuzzing jedes Lesers.

Die Tests der Geräteanbindung laufen gegen die Beschreibungen der Geräte selbst und ein simuliertes
System (`internal/fakesys`: eine Sirene, die für ihre Dauer tönt, Schalter mit Einschaltdauer, der
Zustandsspeicher, der Ereignisstrom): jeder Befehl auf jeder Art von Kanal; eine zweite, getrennte
Prüfung, dass kein Schreibbefehl ohne Zeitbegrenzung hinausgeht; zufällige Abläufe aus Befehlen,
ausfallenden Geräten und verbrauchtem Duty Cycle, nach denen jeder Signalgeber aus ist, dem ein Stopp
galt.

Die Seite (`ui/`, Svelte auf occulite-ui) wird im Browser gegen den Daemon und das simulierte System
(`cmd/fakesystem`) getestet: Scharfschalten, beide Countdowns, Alarm, Stummschalten, Unscharfschalten
und Bestätigen, Scharfschalten über offene Melder, eine Anmeldung, die nur liest, der Test eines
Signalgebers, jede Adresse, in Desktop- und Telefonbreite, hell und dunkel, deutsch und englisch.

## Lizenz

MIT
