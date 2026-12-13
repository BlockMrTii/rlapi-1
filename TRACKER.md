# Betrieb des Trackers

Die Anwendung läuft als einzelner Prozess pro Konto. Der Browser spricht mit diesem Prozess. Nur der Dienst authentifiziert sich bei Epic und PsyNet. Die Oberfläche benötigt keinen externen Cloudflare-Dienst und lädt ihre Skripte und WebAssembly-Dateien lokal.

## Befehle

| Aufruf | Zweck |
|---|---|
| `./rlapi-server -demo` | Beispieldaten und lokale Replay-Wiedergabe ohne Anmeldung |
| `./rlapi-server -login` | Interaktive Gerätecode-Anmeldung mit anschließendem Start |
| `./rlapi-server` | Vorhandene Sitzung verwenden |
| `./rlapi-server -register-device` | Optional ein langfristiges Gerät über die Epic-Autorisierung registrieren. Die Berechtigung dafür kann fehlen. |
| `./rlapi-server -listen 127.0.0.1:9090 -interval 5m` | Anderen lokalen Port und Abfrageabstand einstellen |
| `./rlapi-server -data /privater/pfad` | Eigenes Verzeichnis für Sitzung und Verlauf festlegen |

Starte die Anmeldung und spätere Aufrufe mit demselben Benutzer und Datenverzeichnis. Standardmäßig liegt es unter Linux in `$XDG_CONFIG_HOME/rlapi-tracker` bzw. `~/.config/rlapi-tracker`. Alternativ setzt du `RL_DATA_DIR`. Nach einem erneuten Login ist nur das zuletzt angemeldete Konto aktiv. Bei einer erneuten normalen Anmeldung werden die zuvor lokal gespeicherten Gerätedaten ersetzt.

### Anmeldedaten

- Der normale Weg über `-login` speichert das erneuerbare EOS-Token und die Konto-ID. Das kurzlebige Zugriffstoken bleibt im Arbeitsspeicher.
- Bei `-register-device` autorisierst du ausdrücklich ein dauerhaftes Gerät. Verwende nur ein eigenes Konto und gib den Autorisierungscode ausschließlich am eigenen Terminal ein. Der Terminal-Eingang kann sichtbar sein. Wenn Epic das Verfahren unterstützt, dient die Geräteanmeldung als Rückfall bei einem ungültigen Refresh-Token. Nur bei diesem Verfahren wird ein Geräteschlüssel gespeichert.
- `session.json` enthält **unverschlüsselte Zugangsdaten**. Neue Verzeichnisse werden unter Linux mit Modus `0700` erstellt, neue Dateien mit `0600`. Schütze vorhandene Verzeichnisse, Benutzerkonto und Backups. Keine dieser Dateien gehört in Git, in eine Freigabe oder in einen Support-Chat.
- Bei einer widerrufenen Anmeldung kann ein neuer Login nötig sein. Zum lokalen Abmelden den Dienst beenden und nur die zugehörige `session.json` entfernen. Das widerruft keine bereits bei Epic erteilte Autorisierung. Verwalte diese bei Epic selbst.
- Bei Problemen mit der Verbindung werden neue Versuche mit wachsendem Abstand unternommen. Ein bereits rotiertes Token wird bei Schreibfehlern vor dem nächsten Erneuerungsversuch erneut gespeichert. Der letzte gültige Verlauf bleibt lesbar.

### Betrieb mit systemd

Ein Beispiel für einen persönlichen Linux-Dienst steht in [deploy/rlapi.service](deploy/rlapi.service). Führe diese Befehle im geklonten Projekt aus, nachdem du den Tracker gebaut und die Anmeldung als derselbe Linux-Benutzer abgeschlossen hast. Beende den interaktiven Tracker zuerst.

```sh
install -Dm755 rlapi-server "$HOME/.local/bin/rlapi-server"
install -Dm644 deploy/rlapi.service "$HOME/.config/systemd/user/rlapi.service"
systemctl --user daemon-reload
systemctl --user enable --now rlapi.service
systemctl --user status rlapi.service
```

Der Dienst verwendet das Standard-Datenverzeichnis. Für den Weiterbetrieb nach dem Abmelden muss der Benutzer-Dienstmanager auf dem jeweiligen Server weiterlaufen. Der HTTP-Server lauscht nur auf einer Loopback-IP. Andere Prozesse auf demselben Rechner können die Statistik lesen. Verwende auf einem gemeinsam genutzten System eine geeignete Isolation. Für Fernzugriff empfiehlt sich der SSH-Tunnel im [Schnellstart](README.md#schnellstart).

## Lokale Schnittstelle

Alle Lesezugriffe verwenden die zuletzt vorliegenden Daten. Eine neue Browser-Verbindung löst keine zusätzliche Abfrage an Epic aus.

| Pfad | Inhalt |
|---|---|
| `GET /api/state` | Vollständiger Zustand mit Messungen, Höchstwerten und Spielen |
| `GET /mmr-history` | Rangänderungen, jüngste Messung am Ende |
| `GET /api/matches` | Eigene Spielübersichten, jüngste zuerst |
| `GET /health` | Flags `online` und `demo` |
| `ws://127.0.0.1:8080/ws` | Sofortiger Zustand und danach Aktualisierungen als JSON. Der Stream dient nur zum Lesen. |

Standardmäßig erfolgen Rang- und Matchabfragen alle zwei Minuten. Das einstellbare Minimum beträgt 30 Sekunden. Neue Messungen werden bei geänderten Werten gespeichert. Die MMR-Umrechnung folgt dem Vergleichsfork. Höchstwerte zählen ab der ersten lokalen Beobachtung, ohne automatischen Saisonwechsel. Ein Intervall kann mehrere Spiele enthalten. Die Matchliste verwendet die separaten Spielberichte, unabhängig vom Vorzeichen einer MMR-Änderung.

Der Verlauf ist pro Konto getrennt und auf die letzten 1.000 verschiedenen Matches sowie 12.000 Rangänderungen begrenzt. Für inaktive Modi bleibt der letzte Punkt zusätzlich erhalten. Es gibt keine Garantie für eine vollständige Rückschau vor dem ersten Start. Gespeichert werden die persönlichen Spielwerte, ohne fremde Spielernamen und ohne signierte Replay-Links. Die Matchliste zeigt das eigene Ergebnis zuerst, sofern die Teamzuordnung vorhanden ist.

## Replays

Öffne eine eigene Standard-Soccar-Datei bis 32 MiB im Tab **3D-Replay**. Die Datei wird in einem Browser-Worker ausgewertet. Das Spielgeschehen wird mit einfachen Fahrzeugmodellen und einer neutralen Standardarena dargestellt. Die Arena kann bei Sondermodi abweichen. Erforderlich sind ein aktueller Browser mit WebGL 2, WebAssembly und JavaScript. Replays werden weder automatisch heruntergeladen noch auf den Server hochgeladen. Die Demo ist simuliert.

## Entwicklung

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o rlapi-server ./cmd/server
```

Die Go-Tests nutzen lokale Testserver und simulierte Anmeldungen. Die Abhängigkeiten für die Weboberfläche samt Lizenztexten befinden sich in `cmd/server/web/lib`. Die Standardeinstellungen der Spielversion stammen aus dem SDK. Bestehende Betreiber können, falls erforderlich, die drei SDK-Optionen `RL_GAME_VERSION`, `RL_FEATURE_SET` und `RL_BUILD_SECRET` gemeinsam setzen. Vertrauliche Einstellungen bleiben außerhalb des Projekts.
