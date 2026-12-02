package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestIsGrayscale(t *testing.T) {
	tests := []struct {
		name     string
		color    color.RGBA
		variance int
		want     bool
	}{
		{name: "gray", color: color.RGBA{R: 80, G: 80, B: 80, A: 255}, want: true},
		{name: "color", color: color.RGBA{R: 80, G: 80, B: 81, A: 255}, want: false},
		{name: "within variance", color: color.RGBA{R: 80, G: 80, B: 81, A: 255}, variance: 1, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := image.NewRGBA(image.Rect(0, 0, 1, 1))
			img.SetRGBA(0, 0, tt.color)
			if got := isGrayscale(img, tt.variance); got != tt.want {
				t.Fatalf("isGrayscale() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAnalyzeUpload(t *testing.T) {
	var imageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 80, G: 80, B: 80, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 80, G: 80, B: 81, A: 255})
	if err := png.Encode(&imageData, img); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, &imageData); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("variance", strconv.Itoa(1)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/analyze", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	analyzeUpload(response, request, 0)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	var result struct {
		Grayscale bool   `json:"grayscale"`
		Label     string `json:"label"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		Format    string `json:"format"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Grayscale || result.Label != "Schwarz-Weiß-Bild" || result.Width != 2 || result.Height != 1 || result.Format != "png" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestAnalyzeUploadRejectsInvalidVariance(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("variance", "1oops"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/analyze", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	analyzeUpload(response, request, 0)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestAnalyzeUploadXMPExport(t *testing.T) {
	var imageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 80, G: 80, B: 80, A: 255})
	if err := png.Encode(&imageData, img); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, &imageData); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"variance":  "0",
		"write-xmp": "true",
		"embed-xmp": "true",
		"tag-color": "Test/Farbe",
		"tag-bw":    "Test/SchwarzWeiss",
	} {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/analyze", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	analyzeUpload(response, request, 0)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	if got := response.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("Content-Type = %q, want application/zip", got)
	}
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string][]byte)
	for _, file := range archive.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[file.Name] = data
	}
	if entries["test.png"] == nil || entries["test.png.xmp"] == nil {
		t.Fatalf("expected image and sidecar entries, got %v", archive.File)
	}
	if pngXMPPayload(entries["test.png"]) == nil {
		t.Fatal("exported image is missing embedded XMP")
	}
	if !strings.Contains(string(entries["test.png.xmp"]), "Test/SchwarzWeiss") {
		t.Fatal("sidecar is missing the classification tag")
	}
}
