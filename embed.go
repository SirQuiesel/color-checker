package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
)

const (
	xmpNSJPEG     = "http://ns.adobe.com/xap/1.0/\x00"
	xmpKeywordPNG = "XML:com.adobe.xmp\x00"
)

// embedXMP bettet das XMP-Packet in die Bilddatei selbst ein
// (JPEG: APP1-Segment, PNG: iTXt-Chunk) und lässt Pixeldaten unberührt.
// Es wird atomar geschrieben und nur bei tatsächlicher Änderung.
func embedXMP(path string, xmp []byte) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	var out []byte
	var status string
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		out, status, err = embedPNG(data, xmp)
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		out, status, err = embedJPEG(data, xmp)
	default:
		return "", fmt.Errorf("Einbetten wird nur für JPEG und PNG unterstützt (Sidecar-Datei wurde trotzdem aktualisiert)")
	}
	if err != nil {
		return "", err
	}
	if status == "unverändert" {
		return status, nil
	}

	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, mode); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return status, nil
}

// --- PNG ---

// pngXMPPayload liefert das XMP-Packet aus dem ersten passenden iTXt-Chunk.
func pngXMPPayload(data []byte) []byte {
	pos := 8
	for pos+12 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		end := pos + 12 + length
		if end > len(data) {
			return nil
		}
		if string(data[pos+4:pos+8]) == "iTXt" && bytes.HasPrefix(data[pos+8:], []byte(xmpKeywordPNG)) {
			p := data[pos+8+len(xmpKeywordPNG) : end-4] // ohne CRC
			if len(p) < 2 {
				return nil
			}
			p = p[2:]                // Kompressions-Flag und -Methode (beide 0 = unkomprimiert)
			for i := 0; i < 2; i++ { // Sprach-Tag und übersetzter Schlüssel
				i0 := bytes.IndexByte(p, 0)
				if i0 < 0 {
					return nil
				}
				p = p[i0+1:]
			}
			return p
		}
		pos = end
	}
	return nil
}

// pngXMPChunk baut einen iTXt-Chunk mit dem XMP-Packet (unkomprimiert).
func pngXMPChunk(xmp []byte) []byte {
	payload := make([]byte, 0, len(xmp)+22)
	payload = append(payload, []byte(xmpKeywordPNG)...)
	payload = append(payload, 0x00, 0x00) // Kompressions-Flag und -Methode
	payload = append(payload, 0x00, 0x00) // leeres Sprach-Tag und übersetzter Schlüssel
	payload = append(payload, xmp...)

	out := make([]byte, 12+len(payload))
	binary.BigEndian.PutUint32(out[:4], uint32(len(payload)))
	copy(out[4:8], "iTXt")
	copy(out[8:], payload)
	crc := crc32.ChecksumIEEE(out[4 : 8+len(payload)])
	binary.BigEndian.PutUint32(out[8+len(payload):], crc)
	return out
}

func embedPNG(data, xmp []byte) ([]byte, string, error) {
	if old := pngXMPPayload(data); old != nil && bytes.Equal(old, xmp) {
		return data, "unverändert", nil
	}
	newChunk := pngXMPChunk(xmp)

	out := make([]byte, 0, len(data)+len(newChunk))
	out = append(out, data[:8]...)

	pos := 8
	replaced := false
	existed := false
	for pos+12 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		end := pos + 12 + length
		if end > len(data) {
			return nil, "", fmt.Errorf("korrupter PNG-Chunk bei Offset %d", pos)
		}
		ctype := string(data[pos+4 : pos+8])
		if ctype == "iTXt" && bytes.HasPrefix(data[pos+8:], []byte(xmpKeywordPNG)) {
			existed = true
			if !replaced {
				out = append(out, newChunk...)
				replaced = true
			}
			// alten XMP-Chunk überspringen
		} else {
			if ctype == "IEND" && !replaced {
				out = append(out, newChunk...)
				replaced = true
			}
			out = append(out, data[pos:end]...)
		}
		pos = end
	}
	if pos != len(data) {
		return nil, "", fmt.Errorf("unerwartete Daten nach IEND-Chunk")
	}
	if !replaced {
		return nil, "", fmt.Errorf("kein IEND-Chunk gefunden")
	}
	if existed {
		return out, "XMP-Chunk ersetzt", nil
	}
	return out, "XMP-Chunk eingefügt", nil
}

// --- JPEG ---

// jpegXMPPayload liefert das XMP-Packet aus dem ersten XMP-APP1-Segment.
func jpegXMPPayload(data []byte) []byte {
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return nil
		}
		m := data[pos+1]
		if m == 0xFF { // Füllbytes
			pos++
			continue
		}
		if m == 0xDA || m == 0xD9 || (m >= 0xD0 && m <= 0xD7) || m == 0x01 {
			return nil // ab SOS/EOI gibt es kein APP1 mehr
		}
		segLen := int(binary.BigEndian.Uint16(data[pos+2 : pos+4]))
		if pos+2+segLen > len(data) {
			return nil
		}
		if m == 0xE1 && bytes.HasPrefix(data[pos+4:], []byte(xmpNSJPEG)) {
			return data[pos+4+len(xmpNSJPEG) : pos+2+segLen]
		}
		pos += 2 + segLen
	}
	return nil
}

func embedJPEG(data, xmp []byte) ([]byte, string, error) {
	if old := jpegXMPPayload(data); old != nil && bytes.Equal(old, xmp) {
		return data, "unverändert", nil
	}
	if len(xmpNSJPEG)+len(xmp) > 65533-2 {
		return nil, "", fmt.Errorf("XMP-Packet zu groß für ein JPEG-APP1-Segment (%d Bytes)", len(xmp))
	}
	app1 := make([]byte, 0, 4+len(xmpNSJPEG)+len(xmp))
	app1 = append(app1, 0xFF, 0xE1)
	l := len(xmpNSJPEG) + len(xmp) + 2
	app1 = append(app1, byte(l>>8), byte(l))
	app1 = append(app1, []byte(xmpNSJPEG)...)
	app1 = append(app1, xmp...)

	out := make([]byte, 0, len(data)+len(app1))
	out = append(out, data[:2]...) // SOI

	pos := 2
	replaced := false
	existed := false
	for pos < len(data) {
		if pos+2 > len(data) || data[pos] != 0xFF {
			return nil, "", fmt.Errorf("korruptes JPEG bei Offset %d", pos)
		}
		m := data[pos+1]
		if m == 0xFF { // Füllbytes
			out = append(out, 0xFF)
			pos++
			continue
		}
		// Marker ohne Längenfeld: ab hier (spätestens vor SOS) einfügen
		if m == 0xDA || m == 0xD9 || (m >= 0xD0 && m <= 0xD7) || m == 0x01 {
			if !replaced {
				out = append(out, app1...)
				replaced = true
			}
			out = append(out, data[pos:]...)
			pos = len(data)
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[pos+2 : pos+4]))
		end := pos + 2 + segLen
		if end > len(data) {
			return nil, "", fmt.Errorf("korruptes JPEG bei Offset %d", pos)
		}
		if m == 0xE1 && bytes.HasPrefix(data[pos+4:], []byte(xmpNSJPEG)) {
			existed = true
			if !replaced {
				out = append(out, app1...)
				replaced = true
			}
			// altes XMP-Segment überspringen
		} else {
			out = append(out, data[pos:end]...)
		}
		pos = end
	}
	if !replaced {
		return nil, "", fmt.Errorf("kein Einfügepunkt gefunden (kein SOS/EOI)")
	}
	if existed {
		return out, "APP1-Segment ersetzt", nil
	}
	return out, "APP1-Segment eingefügt", nil
}
