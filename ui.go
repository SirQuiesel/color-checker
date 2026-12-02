package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxUploadSize = 50 << 20
const maxImagePixels = 80_000_000

const uiHTML = `<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Color Checker</title>
  <style>
    :root { color-scheme: light dark; font-family: system-ui, sans-serif; color: #17211c; background: #f3f6f2; }
    * { box-sizing: border-box; }
    body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px; }
    main { width: min(100%, 620px); padding: clamp(24px, 6vw, 48px); background: white; border: 1px solid #dfe7df; border-radius: 20px; box-shadow: 0 16px 48px #16332112; }
    h1 { margin: 0 0 8px; font-size: clamp(1.7rem, 5vw, 2.4rem); letter-spacing: -.04em; }
    .intro { margin: 0 0 28px; color: #56645a; line-height: 1.5; }
    .drop { display: grid; place-items: center; min-height: 190px; padding: 24px; border: 2px dashed #b6c8b9; border-radius: 14px; background: #f8faf8; text-align: center; cursor: pointer; }
    .drop:hover, .drop.active { border-color: #27844d; background: #f0f8f2; }
    .drop strong { display: block; margin-bottom: 6px; }
    .drop span { color: #657369; font-size: .9rem; }
    input[type=file] { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0, 0, 0, 0); }
    .controls { display: flex; align-items: center; gap: 14px; margin-top: 22px; }
    label { font-weight: 600; }
    input[type=range] { flex: 1; accent-color: #27844d; }
    output { min-width: 3ch; text-align: right; font-variant-numeric: tabular-nums; }
    .options { display: grid; gap: 12px; margin: 20px 0 0; padding: 16px; border: 1px solid #dfe7df; border-radius: 12px; }
    .options legend { padding: 0 6px; font-weight: 700; }
    .options label { display: flex; align-items: center; gap: 9px; font-size: .92rem; }
    .options input[type=checkbox] { accent-color: #27844d; }
    .options input[type=text] { width: 100%; padding: 9px 10px; border: 1px solid #cbd6cc; border-radius: 7px; color: inherit; background: transparent; font: inherit; }
    .options small { color: #657369; line-height: 1.4; }
    button { width: 100%; margin-top: 24px; padding: 13px 18px; border: 0; border-radius: 10px; background: #247a45; color: white; font: inherit; font-weight: 700; cursor: pointer; }
    button:disabled { opacity: .55; cursor: wait; }
    #result { margin-top: 22px; padding: 16px; border-radius: 10px; background: #f1f5f2; line-height: 1.5; }
    #result[hidden] { display: none; }
    #result.bw { background: #eef5f0; color: #1b6135; }
    #result.color { background: #fff3e8; color: #82440f; }
    #result.error { background: #fff0ef; color: #9a2922; }
    .filename { overflow-wrap: anywhere; font-weight: 600; }
    .hint { margin: 16px 0 0; color: #657369; font-size: .82rem; }
    @media (prefers-color-scheme: dark) {
      :root { color-scheme: dark; color: #e8eee9; background: #121915; }
      main { background: #1b241e; border-color: #334138; box-shadow: none; }
      .intro, .drop span, .hint { color: #a7b5aa; }
      .drop { background: #202b23; border-color: #526457; }
      .drop:hover, .drop.active { background: #22372a; border-color: #5da879; }
      .options { border-color: #334138; }
      .options input[type=text] { border-color: #526457; }
      .options small { color: #a7b5aa; }
      #result { background: #263229; }
      #result.bw { background: #203a29; color: #9fe0ae; }
      #result.color { background: #3a2d21; color: #ffd0a0; }
      #result.error { background: #402624; color: #ffb6ae; }
    }
  </style>
</head>
<body>
  <main>
    <h1>Color Checker</h1>
    <p class="intro">Prüfe, ob ein Bild Schwarz-Weiß oder farbig ist. Das Bild wird nur lokal auf diesem Gerät verarbeitet.</p>
    <form id="form">
      <label class="drop" id="drop" for="image">
        <span><strong id="file-label">Bild auswählen oder hier ablegen</strong>PNG, JPEG oder GIF · maximal 50 MB</span>
      </label>
      <input id="image" name="image" type="file" accept="image/png,image/jpeg,image/gif" required>
      <div class="controls">
        <label for="variance">Varianz</label>
        <input id="variance" name="variance" type="range" min="0" max="255" value="__VARIANCE__">
        <output id="variance-value" for="variance">__VARIANCE__</output>
      </div>
      <!-- XMP_EXPORT_OPTIONS -->
      <button id="submit" type="submit">Bild prüfen</button>
    </form>
    <div id="result" role="status" aria-live="polite" hidden></div>
    <p class="hint">Varianz 0 verlangt identische RGB-Kanäle. Ein höherer Wert toleriert kleine Farbabweichungen.</p>
  </main>
  <script>
    const form = document.querySelector("#form");
    const input = document.querySelector("#image");
    const drop = document.querySelector("#drop");
    const result = document.querySelector("#result");
    const button = document.querySelector("#submit");
    const variance = document.querySelector("#variance");
    const value = document.querySelector("#variance-value");

    variance.addEventListener("input", () => value.value = variance.value);
    input.addEventListener("change", () => {
      document.querySelector("#file-label").textContent = input.files[0]?.name || "Bild auswählen oder hier ablegen";
      result.hidden = true;
    });
    for (const event of ["dragenter", "dragover"]) drop.addEventListener(event, e => { e.preventDefault(); drop.classList.add("active"); });
    for (const event of ["dragleave", "drop"]) drop.addEventListener(event, e => { e.preventDefault(); drop.classList.remove("active"); });
    drop.addEventListener("drop", e => {
      if (e.dataTransfer.files.length) {
        input.files = e.dataTransfer.files;
        input.dispatchEvent(new Event("change"));
      }
    });
    form.addEventListener("submit", async e => {
      e.preventDefault();
      if (!input.files.length) return;
      button.disabled = true;
      button.textContent = "Wird geprüft …";
      result.hidden = true;
      const body = new FormData(form);
      try {
        const response = await fetch("/api/analyze", { method: "POST", body });
        if (!response.ok) {
          const data = await response.json();
          throw new Error(data.error || "Die Prüfung ist fehlgeschlagen.");
        }
        const isExport = response.headers.get("Content-Type")?.includes("application/zip");
        const grayscale = response.headers.get("X-Color-Checker-Grayscale") === "true";
        result.className = grayscale ? "bw" : "color";
        if (isExport) {
          const blob = await response.blob();
          const url = URL.createObjectURL(blob);
          const link = document.createElement("a");
          link.href = url;
          link.download = "color-checker-export.zip";
          link.click();
          setTimeout(() => URL.revokeObjectURL(url), 1000);
          result.textContent = (grayscale ? "Schwarz-Weiß-Bild" : "Farbbild") + " · Export wurde heruntergeladen.";
        } else {
          const data = await response.json();
          result.textContent = data.label + " · " + data.width + " × " + data.height + " Pixel · " + data.format.toUpperCase();
        }
      } catch (error) {
        result.className = "error";
        result.textContent = error.message || "Verbindung zur Anwendung fehlgeschlagen.";
      } finally {
        result.hidden = false;
        button.disabled = false;
        button.textContent = "Bild prüfen";
      }
    });
  </script>
</body>
</html>`

func serveUI(address string, defaultVariance int) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		page := strings.ReplaceAll(uiHTML, "__VARIANCE__", strconv.Itoa(defaultVariance))
		page = strings.ReplaceAll(page, "<!-- XMP_EXPORT_OPTIONS -->", xmpUIOptions)
		fmt.Fprint(w, page)
	})
	mux.HandleFunc("/api/analyze", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}
		analyzeUpload(w, r, defaultVariance)
	})

	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("Color Checker UI: http://%s\nMit Strg+C beenden.\n", address)
	return server.ListenAndServe()
}

const xmpUIOptions = `<fieldset class="options">
  <legend>Metadaten exportieren (optional)</legend>
  <label><input type="checkbox" name="write-xmp" value="true"> DigiKam-XMP-Sidecar in den Export aufnehmen</label>
  <label for="tag-color">Tag für Farbbilder</label>
  <input id="tag-color" type="text" name="tag-color" value="ICAn/ICAn1/Formal/Farbe/Farbig">
  <label for="tag-bw">Tag für Schwarz-Weiß-Bilder</label>
  <input id="tag-bw" type="text" name="tag-bw" value="ICAn/ICAn1/Formal/Farbe/SchwarzWeiss">
  <label><input type="checkbox" name="embed-xmp" value="true"> XMP zusätzlich in das exportierte JPEG/PNG einbetten</label>
  <small>Aktivierte Exporte werden als ZIP heruntergeladen; das Originalbild bleibt unverändert. GIF unterstützt nur Sidecar-Dateien.</small>
</fieldset>`

func analyzeUpload(w http.ResponseWriter, r *http.Request, defaultVariance int) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+(1<<20))
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		writeUIError(w, "Ungültige Anfrage oder Bild größer als 50 MB.", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	variance := defaultVariance
	if raw := r.FormValue("variance"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 255 {
			writeUIError(w, "Die Varianz muss zwischen 0 und 255 liegen.", http.StatusBadRequest)
			return
		}
		variance = parsed
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeUIError(w, "Bitte wähle ein Bild aus.", http.StatusBadRequest)
		return
	}
	defer file.Close()
	if header.Size > maxUploadSize {
		writeUIError(w, "Das Bild ist größer als 50 MB.", http.StatusRequestEntityTooLarge)
		return
	}

	config, format, err := image.DecodeConfig(file)
	if err != nil {
		writeUIError(w, "Das Bildformat wird nicht unterstützt oder die Datei ist beschädigt.", http.StatusBadRequest)
		return
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		writeUIError(w, "Das Bild überschreitet die maximale Größe von 80 Megapixeln.", http.StatusRequestEntityTooLarge)
		return
	}
	if _, err := file.Seek(0, 0); err != nil {
		writeUIError(w, "Das Bild konnte nicht gelesen werden.", http.StatusBadRequest)
		return
	}
	img, _, err := image.Decode(file)
	if err != nil {
		writeUIError(w, "Das Bild konnte nicht decodiert werden.", http.StatusBadRequest)
		return
	}

	grayscale := isGrayscale(img, variance)
	label := "Farbbild"
	if grayscale {
		label = "Schwarz-Weiß-Bild"
	}
	writeXMP := r.FormValue("write-xmp") == "true"
	embedXMPFlag := r.FormValue("embed-xmp") == "true"
	if writeXMP || embedXMPFlag {
		tagColor := r.FormValue("tag-color")
		if tagColor == "" {
			tagColor = "ICAn/ICAn1/Formal/Farbe/Farbig"
		}
		tagBW := r.FormValue("tag-bw")
		if tagBW == "" {
			tagBW = "ICAn/ICAn1/Formal/Farbe/SchwarzWeiss"
		}
		if !validTagPath(tagColor) || !validTagPath(tagBW) || tagColor == tagBW {
			writeUIError(w, "Bitte gib zwei unterschiedliche, gültige Tag-Pfade ein.", http.StatusBadRequest)
			return
		}
		if err := writeXMPExport(w, file, header.Filename, grayscale, writeXMP, embedXMPFlag, tagColor, tagBW); err != nil {
			writeUIError(w, "XMP-Export fehlgeschlagen: "+err.Error(), http.StatusBadRequest)
			return
		}
		return
	}
	writeUIJSON(w, http.StatusOK, map[string]any{
		"grayscale": grayscale,
		"label":     label,
		"width":     config.Width,
		"height":    config.Height,
		"format":    format,
	})
}

func validTagPath(tag string) bool {
	if strings.TrimSpace(tag) == "" {
		return false
	}
	for _, part := range strings.Split(tag, "/") {
		if strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

func writeXMPExport(w http.ResponseWriter, source io.ReadSeeker, originalName string, grayscale, writeSidecar, embed bool, tagColor, tagBW string) error {
	temp, err := os.CreateTemp("", "color-checker-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	defer os.Remove(tempPath + ".xmp")
	defer os.Remove(tempPath + ".tmp")

	if _, err := source.Seek(0, io.SeekStart); err != nil {
		temp.Close()
		return err
	}
	if _, err := io.Copy(temp, source); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	tag, other := tagColor, tagBW
	if grayscale {
		tag, other = tagBW, tagColor
	}
	xmpPath := tempPath + ".xmp"
	update, err := updateXMP(xmpPath, tag, other)
	if err != nil {
		return err
	}
	if writeSidecar {
		if err := update.writeSidecar(xmpPath); err != nil {
			return err
		}
	}
	if embed {
		packet, err := update.doc.WriteToString()
		if err != nil {
			return err
		}
		if _, err := embedXMP(tempPath, []byte(packet)); err != nil {
			return err
		}
	}

	filename := filepath.Base(strings.ReplaceAll(originalName, `\`, "/"))
	if filename == "." || filename == ".." || filename == "/" || filename == "" {
		filename = "bild"
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	imageEntry, err := writer.Create(filename)
	if err != nil {
		writer.Close()
		return err
	}
	imageFile, err := os.Open(tempPath)
	if err != nil {
		writer.Close()
		return err
	}
	_, copyErr := io.Copy(imageEntry, imageFile)
	closeErr := imageFile.Close()
	if copyErr != nil {
		writer.Close()
		return copyErr
	}
	if closeErr != nil {
		writer.Close()
		return closeErr
	}
	if writeSidecar {
		sidecarEntry, err := writer.Create(filename + ".xmp")
		if err != nil {
			writer.Close()
			return err
		}
		sidecar, err := os.Open(xmpPath)
		if err != nil {
			writer.Close()
			return err
		}
		_, copyErr = io.Copy(sidecarEntry, sidecar)
		closeErr = sidecar.Close()
		if copyErr != nil {
			writer.Close()
			return copyErr
		}
		if closeErr != nil {
			writer.Close()
			return closeErr
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename + ".zip"}))
	w.Header().Set("X-Color-Checker-Grayscale", strconv.FormatBool(grayscale))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(archive.Bytes()); err != nil {
		log.Printf("XMP-Export konnte nicht vollständig übertragen werden: %v", err)
	}
	return nil
}

func writeUIError(w http.ResponseWriter, message string, status int) {
	writeUIJSON(w, status, map[string]string{"error": message})
}

func writeUIJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
