# color-checker

Ein Kommandozeilen-Tool in Go, das prüft, ob ein Bild ein Schwarz-Weiß-Bild oder ein Farbbild ist.

## Funktionsweise

Das Programm iteriert über alle Pixel des Bildes und prüft, ob die drei Farbkanäle (R, G, B) eines Pixels bis auf die gegebene Varianz denselben Wert enthalten:

- **Schwarz-Weiß-Bild**: Für jeden Pixel gilt die maximale Differenz zwischen den Farbkanälen ≤ Varianz
- **Farbbild**: Mindestens ein Pixel überschreitet die Varianz

Das Programm bricht früh ab, sobald ein Pixel die Bedingung verletzt.

## Voraussetzungen

- [Go](https://go.dev/) (Standardbibliothek, keine externen Abhängigkeiten)

## Build

```bash
go build -o color-checker .
```

## Verwendung

```bash
# Web-UI im Browser starten
./color-checker -ui

# Mit expliziter Varianz
./color-checker -i pfad/zum/bild.png -v 5

# Mit Default-Varianz (0)
./color-checker -i pfad/zum/bild.png
```

### Flags

| Flag | Beschreibung | Default |
|------|--------------|---------|
| `-i` | Bildpfad für den CLI-Modus | – |
| `-v` | Varianz (0–255, maximale erlaubte Differenz zwischen den Farbkanälen) | `0` |
| `-ui` | Plattformübergreifende Web-UI starten | aus |
| `-listen` | Adresse für die Web-UI | `127.0.0.1:8080` |

Die Web-UI läuft lokal im Browser und funktioniert unter Linux, Windows und
macOS. Nach `./color-checker -ui` die angezeigte Adresse öffnen. Bilder werden
nicht an externe Server übertragen oder dauerhaft gespeichert; unterstützt
werden PNG, JPEG und GIF bis 50 MB und 80 Megapixel. Mit `-ui -v 5` lässt sich
ein voreingestellter Toleranzwert angeben. Die Web-UI bindet standardmäßig
ausschließlich an `localhost`; andere `-listen`-Adressen sollten nur in
vertrauenswürdigen Netzwerken genutzt werden.

### Beispiele

```bash
# Strengste Prüfung: R, G, B müssen exakt gleich sein
./color-checker -i foto.jpg

# Toleranz für JPEG-Kompressionsartefakte
./color-checker -i gescanntes_dokument.png -v 10
```

## Unterstützte Bildformate

PNG, JPEG und GIF.

## Lizenz

MIT
