# color-checker

Ein Kommandozeilen-Tool in Go, das prüft, ob ein Bild ein Schwarz-Weiß-Bild oder ein Farbbild ist.

## Funktionsweise

Das Programm iteriert über alle Pixel des Bildes und prüft, ob die drei Farbkanäle (R, G, B) eines Pixels bis auf die gegebene Varianz denselben Wert enthalten:

- **Schwarz-Weiß-Bild**: Für jeden Pixel gilt die maximale Differenz zwischen den Farbkanälen ≤ Varianz
- **Farbbild**: Mindestens ein Pixel überschreitet die Varianz

Das Programm bricht früh ab, sobald ein Pixel die Bedingung verletzt.

## Voraussetzungen

- [Go](https://go.dev/)
- Eine einzige reine Go-Abhängigkeit: [beevik/etree](https://github.com/beevik/etree) (für das XMP-Merging)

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

# Ergebnis zusätzlich in die XMP-Sidecar-Datei schreiben (für DigiKam)
./color-checker -i pfad/zum/bild.png -xmp

# Ergebnis zusätzlich in die Bilddatei selbst einbetten
./color-checker -i pfad/zum/bild.jpg -embed

# Beides zusammen
./color-checker -i pfad/zum/bild.jpg -xmp -embed
```

### Flags

| Flag | Beschreibung | Default |
|------|--------------|---------|
| `-i` | Bildpfad für den CLI-Modus | – |
| `-v` | Varianz (0–255, maximale erlaubte Differenz zwischen den Farbkanälen) | `0` |
| `-xmp` | Ergebnis als Tag in die XMP-Sidecar-Datei (`<bild>.xmp`) schreiben | aus |
| `-embed` | XMP zusätzlich in die Bilddatei selbst einbetten (JPEG: APP1-Segment, PNG: iTXt-Chunk) | aus |
| `-tag-color` | Tag-Pfad, der für Farbbilder eingetragen wird | `ICAn/ICAn1/Formal/Farbe/Farbig` |
| `-tag-bw` | Tag-Pfad, der für Schwarz-Weiß-Bilder eingetragen wird | `ICAn/ICAn1/Formal/Farbe/SchwarzWeiss` |
| `-ui` | Plattformübergreifende Web-UI starten | aus |
| `-listen` | Adresse für die Web-UI | `127.0.0.1:8080` |

Die Web-UI läuft lokal im Browser und funktioniert unter Linux, Windows und
macOS. Nach `./color-checker -ui` die angezeigte Adresse öffnen. Bilder werden
nicht an externe Server übertragen oder dauerhaft gespeichert; unterstützt
werden PNG, JPEG und GIF bis 50 MB und 80 Megapixel. Mit `-ui -v 5` lässt sich ein voreingestellter
Toleranzwert angeben. In der Web-UI können XMP-Sidecar und Einbettung in ein
JPEG-/PNG-Exportbild gewählt werden; die erzeugten Dateien werden als ZIP
heruntergeladen und das Original bleibt unverändert. GIF unterstützt nur
Sidecar-Dateien. Die Web-UI bindet standardmäßig ausschließlich an `localhost`;
andere `-listen`-Adressen sollten nur in vertrauenswürdigen Netzwerken genutzt
werden.

### Beispiele

```bash
# Strengste Prüfung: R, G, B müssen exakt gleich sein
./color-checker -i foto.jpg

# Toleranz für JPEG-Kompressionsartefakte
./color-checker -i gescanntes_dokument.png -v 10
```

## Ergebnisse in DigiKam exportieren (XMP)

Mit dem Flag `-xmp` schreibt das Programm das Klassifikationsergebnis als Tag
in die DigiKam-Sidecar-Datei (`<bild>.jpg.xmp`) direkt neben dem Bild. Dabei
werden alle fünf Tag-Listen gepflegt, die DigiKam selbst konsistent hält
(`digiKam:TagsList`, `MicrosoftPhoto:LastKeywordXMP`, `lr:hierarchicalSubject`,
`mediapro:CatalogSets`, `dc:subject`) — inklusive der jeweils richtigen
Hierarchie-Schreibweise (`/` bzw. `|`).

Verhalten beim Schreiben:

- **Sidecar existiert** → der Ergebnis-Tag wird in die bestehenden Listen
  eingefügt; das exklusive Gegenstück (`-tag-bw` bzw. `-tag-color`) wird
  entfernt. Alle übrigen Metadaten (Beschreibungen, Kategorien, Labels …)
  bleiben unverändert.
- **Sidecar existiert nicht** → es wird im DigiKam-typischen Format neu angelegt.
- **Nichts zu ändern** → die Datei wird gar nicht angefasst.
- Der Gegenstandspfad wird über die Namespace-URIs aufgelöst, nicht über
  wörtliche Prefixe — die Datei bleibt also auch dann gültig, wenn eine
  Tag-Liste in der Datei noch nicht deklariert war.

In DigiKam anschließend die Metadaten neu einlesen lassen
(Einstellungen → Metadata → Sidecars: Lesen aus Sidecar-Dateien aktivieren).
Die Tags erscheinen in der gewohnten Hierarchie, z. B. `Formal/Farbe/SchwarzWeiss`.

### Einbetten in die Bilddatei (`-embed`)

Mit `-embed` wird dasselbe XMP-Packet zusätzlich in die Bilddatei selbst
geschrieben — bei JPEG als `APP1`-Segment (Namespace
`http://ns.adobe.com/xap/1.0/`), bei PNG als `iTXt`-Chunk (Schlüssel
`XML:com.adobe.xmp`). Die Pixeldaten werden dabei nicht angefasst und nicht
neu kodiert; nur das XMP-Segment bzw. -Chunk wird eingefügt oder ersetzt,
der Rest der Datei bleibt byteidentisch. Ein bereits vorhandenes XMP-Packet
wird ersetzt; ist der Inhalt identisch, bleibt die Datei unberührt. Bei
anderen Formaten (z. B. GIF) ist das Einbetten nicht möglich — das Sidecar
wird trotzdem geschrieben.

## Unterstützte Bildformate

PNG, JPEG und GIF.

## Lizenz

MIT
