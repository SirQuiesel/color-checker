package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"
)

func main() {
	imagePath := flag.String("i", "", "Pfad zum Bild (erforderlich)")
	variance := flag.Int("v", 0, "Varianz (Default: 0)")
	writeXMP := flag.Bool("xmp", false, "Ergebnis als Tag in die XMP-Sidecar-Datei (<bild>.xmp) schreiben")
	embedXMPFlag := flag.Bool("embed", false, "XMP zusätzlich in die Bilddatei selbst einbetten (JPEG: APP1, PNG: iTXt)")
	tagColor := flag.String("tag-color", "ICAn/ICAn1/Formal/Farbe/Farbig", "Tag-Pfad für Farbbilder")
	tagBW := flag.String("tag-bw", "ICAn/ICAn1/Formal/Farbe/SchwarzWeiss", "Tag-Pfad für Schwarz-Weiß-Bilder")
	uiMode := flag.Bool("ui", false, "Web-UI starten")
	listenAddr := flag.String("listen", "127.0.0.1:8080", "Adresse für die Web-UI")

	flag.Parse()

	if *uiMode {
		if *imagePath != "" || *writeXMP || *embedXMPFlag {
			fmt.Fprintln(os.Stderr, "Fehler: -ui kann nicht mit -i, -xmp oder -embed kombiniert werden")
			os.Exit(1)
		}
		if *variance < 0 || *variance > 255 {
			fmt.Fprintln(os.Stderr, "Fehler: Die Varianz muss zwischen 0 und 255 liegen")
			os.Exit(1)
		}
		if err := serveUI(*listenAddr, *variance); err != nil {
			fmt.Fprintf(os.Stderr, "Fehler beim Starten der Web-UI: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *imagePath == "" {
		fmt.Println("Fehler: Bitte geben Sie einen Bildpfad mit -i an")
		flag.Usage()
		os.Exit(1)
	}
	if *variance < 0 || *variance > 255 {
		fmt.Println("Fehler: Die Varianz muss zwischen 0 und 255 liegen")
		os.Exit(1)
	}

	file, err := os.Open(*imagePath)
	if err != nil {
		fmt.Printf("Fehler beim Öffnen der Datei: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		fmt.Printf("Fehler beim Decodieren des Bildes: %v\n", err)
		os.Exit(1)
	}

	isBW := isGrayscale(img, *variance)
	if isBW {
		fmt.Println("Schwarz-Weiß-Bild")
	} else {
		fmt.Println("Farbbild")
	}
	if *writeXMP || *embedXMPFlag {
		tag := *tagColor
		other := *tagBW
		if isBW {
			tag = *tagBW
			other = *tagColor
		}
		xmpPath := *imagePath + ".xmp"
		upd, err := updateXMP(xmpPath, tag, other)
		if err != nil {
			fmt.Printf("Fehler beim Aktualisieren der XMP-Daten: %v\n", err)
			os.Exit(1)
		}
		if *writeXMP {
			if upd.changed {
				if err := upd.writeSidecar(xmpPath); err != nil {
					fmt.Printf("Fehler beim Schreiben der XMP-Datei: %v\n", err)
					os.Exit(1)
				}
				fmt.Printf("XMP-Sidecar aktualisiert: %s (%s)\n", xmpPath, strings.Join(upd.statuses, ", "))
			} else {
				fmt.Printf("XMP-Sidecar unverändert: %s\n", xmpPath)
			}
		}
		if *embedXMPFlag {
			xmpBytes, err := upd.doc.WriteToString()
			if err != nil {
				fmt.Printf("Fehler beim Serialisieren der XMP-Daten: %v\n", err)
				os.Exit(1)
			}
			status, err := embedXMP(*imagePath, []byte(xmpBytes))
			if err != nil {
				fmt.Printf("Fehler beim Einbetten der XMP-Daten: %v\n", err)
				os.Exit(1)
			}
			if status == "unverändert" {
				fmt.Printf("XMP in Bilddatei unverändert: %s\n", *imagePath)
			} else {
				fmt.Printf("XMP in Bilddatei geschrieben: %s (%s)\n", *imagePath, status)
			}
		}
	}
}

func isGrayscale(img image.Image, variance int) bool {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()

			// RGBA gibt Werte im Bereich 0-65535 zurück, also >> 8 für 0-255
			r8 := uint8(r >> 8)
			g8 := uint8(g >> 8)
			b8 := uint8(b >> 8)

			if maxDiff(r8, g8, b8) > uint8(variance) {
				return false
			}
		}
	}
	return true
}

func maxDiff(r, g, b uint8) uint8 {
	diffRG := abs(int(r) - int(g))
	diffRB := abs(int(r) - int(b))
	diffGB := abs(int(g) - int(b))
	return uint8(math.Max(float64(diffRG), float64(math.Max(float64(diffRB), float64(diffGB)))))
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
