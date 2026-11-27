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

	flag.Parse()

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

	bounds := img.Bounds()
	isGrayscale := true

	for y := bounds.Min.Y; y < bounds.Max.Y && isGrayscale; y++ {
		for x := bounds.Min.X; x < bounds.Max.X && isGrayscale; x++ {
			col := img.At(x, y)
			r, g, b, _ := col.RGBA()

			// RGBA gibt Werte im Bereich 0-65535 zurück, also >> 8 für 0-255
			r8 := uint8(r >> 8)
			g8 := uint8(g >> 8)
			b8 := uint8(b >> 8)

			maxDiff := maxDiff(r8, g8, b8)
			if maxDiff > uint8(*variance) {
				isGrayscale = false
			}
		}
	}

	if isGrayscale {
		fmt.Println("Schwarz-Weiß-Bild")
	} else {
		fmt.Println("Farbbild")
	}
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
