package main

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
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
        const data = await response.json();
        if (!response.ok) throw new Error(data.error || "Die Prüfung ist fehlgeschlagen.");
        result.className = data.grayscale ? "bw" : "color";
        result.textContent = data.label + " · " + data.width + " × " + data.height + " Pixel · " + data.format.toUpperCase();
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
	writeUIJSON(w, http.StatusOK, map[string]any{
		"grayscale": grayscale,
		"label":     label,
		"width":     config.Width,
		"height":    config.Height,
		"format":    format,
	})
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
