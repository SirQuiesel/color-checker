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
)

func main() {
	imagePath := flag.String("i", "", "Pfad zum Bild (erforderlich)")
	variance := flag.Int("v", 0, "Varianz (Default: 0)")
	uiMode := flag.Bool("ui", false, "Web-UI starten")
	listenAddr := flag.String("listen", "127.0.0.1:8080", "Adresse für die Web-UI")

	flag.Parse()

	if *uiMode {
		if *imagePath != "" {
			fmt.Fprintln(os.Stderr, "Fehler: -ui und -i können nicht zusammen verwendet werden")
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

	if isGrayscale(img, *variance) {
		fmt.Println("Schwarz-Weiß-Bild")
	} else {
		fmt.Println("Farbbild")
	}
}

func isGrayscale(img image.Image, variance int) bool {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if maxDiff(uint8(r>>8), uint8(g>>8), uint8(b>>8)) > uint8(variance) {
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
