package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/beevik/etree"
)

const (
	nsRDF      = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	nsDigiKam  = "http://www.digikam.org/ns/1.0/"
	nsLR       = "http://ns.adobe.com/lightroom/1.0/"
	nsMSPhoto  = "http://ns.microsoft.com/photo/1.0/"
	nsMediaPro = "http://ns.iview-multimedia.com/mediapro/1.0/"
	nsDC       = "http://purl.org/dc/elements/1.1/"
)

// tagList beschreibt eine der Tag-Listen, die DigiKam beim Schreiben von
// Metadaten konsistent in der XMP-Datei hält.
type tagList struct {
	uri       string // Namespace-URI
	local     string // lokaler Elementname
	container string // rdf:Seq oder rdf:Bag
	sep       string // Hierarchie-Trennzeichen; "" = nur Blattnamen (dc:subject)
}

var digikamTagLists = []tagList{
	{nsDigiKam, "TagsList", "Seq", "/"},
	{nsMSPhoto, "LastKeywordXMP", "Bag", "/"},
	{nsLR, "hierarchicalSubject", "Bag", "|"},
	{nsMediaPro, "CatalogSets", "Bag", "|"},
	{nsDC, "subject", "Bag", ""},
}

var canonicalPrefixes = map[string]string{
	nsDigiKam:  "digiKam",
	nsLR:       "lr",
	nsMSPhoto:  "MicrosoftPhoto",
	nsMediaPro: "mediapro",
	nsDC:       "dc",
}

// Vorlage für neu anzulegende Sidecar-Dateien; entspricht dem Aufbau,
// den DigiKam (via Exiv2) selbst schreibt.
const xmpTemplate = `<?xpacket begin="__BOM__" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/" x:xmptk="color-checker">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:digiKam="http://www.digikam.org/ns/1.0/"
    xmlns:lr="http://ns.adobe.com/lightroom/1.0/"
    xmlns:MicrosoftPhoto="http://ns.microsoft.com/photo/1.0/"
    xmlns:mediapro="http://ns.iview-multimedia.com/mediapro/1.0/"
    xmlns:dc="http://purl.org/dc/elements/1.1/">
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`

// xmpUpdate hält das aktualisierte XMP-Dokument samt Statusinformationen.
type xmpUpdate struct {
	doc      *etree.Document
	statuses []string
	changed  bool // Inhalt weicht von der existierenden Sidecar-Datei ab
	fresh    bool // Sidecar-Datei existierte noch nicht
}

// updateXMP liest die Sidecar-Datei (oder erzeugt eine Vorlage), trägt
// tagPath in allen DigiKam-Tag-Listen ein und entfernt dort das exklusive
// Gegenstück otherPath. Es schreibt noch nichts auf die Platte.
func updateXMP(xmpPath, tagPath, otherPath string) (*xmpUpdate, error) {
	upd := &xmpUpdate{}
	doc := etree.NewDocument()
	data, err := os.ReadFile(xmpPath)
	switch {
	case err == nil:
		if err := doc.ReadFromString(string(data)); err != nil {
			return nil, fmt.Errorf("%s ist kein gültiges XML: %w", xmpPath, err)
		}
	case os.IsNotExist(err):
		if err := doc.ReadFromString(strings.Replace(xmpTemplate, "__BOM__", "\ufeff", 1)); err != nil {
			return nil, err
		}
		upd.fresh = true
	default:
		return nil, err
	}
	upd.doc = doc

	root := doc.Root()
	if root == nil {
		return nil, fmt.Errorf("%s enthält kein x:xmpmeta-Element", xmpPath)
	}
	desc := findByURI(root, nsRDF, "Description")
	if desc == nil {
		return nil, fmt.Errorf("kein rdf:Description in %s gefunden", xmpPath)
	}
	rdfPrefix := prefixForURI(root, nsRDF, "rdf")

	for _, l := range digikamTagLists {
		value := listValue(l, tagPath)
		remove := ""
		if otherPath != "" && otherPath != tagPath {
			remove = listValue(l, otherPath)
		}
		s, err := ensureListEntry(root, desc, l, value, remove, rdfPrefix)
		if err != nil {
			return nil, err
		}
		if s != "bereits vorhanden" {
			upd.changed = true
		}
		upd.statuses = append(upd.statuses, fmt.Sprintf("%s: %s", l.local, s))
	}
	return upd, nil
}

// writeSidecar schreibt das aktualisierte XMP atomar in die Sidecar-Datei.
// Ist nichts zu ändern, wird die Datei nicht angefasst.
func (u *xmpUpdate) writeSidecar(xmpPath string) error {
	if !u.changed {
		return nil
	}
	if u.fresh {
		// Frisch angelegte Dateien dürfen ohne Bedenken neu formatiert werden;
		// bestehende Dateien bleiben exakt in ihrer Struktur erhalten.
		u.doc.Indent(2)
	}
	out, err := u.doc.WriteToString()
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(xmpPath); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp := xmpPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(out), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, xmpPath); err != nil {
		return err
	}
	return nil
}

// listValue wandelt einen "/"-hierarchischen Tag-Pfad in die Darstellung um,
// die die jeweilige Tag-Liste verwendet.
func listValue(l tagList, tagPath string) string {
	if l.sep == "" {
		return tagPath[strings.LastIndex(tagPath, "/")+1:]
	}
	if l.sep != "/" {
		return strings.ReplaceAll(tagPath, "/", l.sep)
	}
	return tagPath
}

// ensureListEntry hängt value an die Tag-Liste an (sofern nicht vorhanden),
// entfernt remove-Vorkommen und liefert einen Kurzstatus zurück.
func ensureListEntry(root, desc *etree.Element, l tagList, value, remove, rdfPrefix string) (string, error) {
	arr := findByURI(root, l.uri, l.local)
	if arr == nil {
		prefix, err := ensureNamespace(root, desc, l.uri)
		if err != nil {
			return "", err
		}
		arr = desc.CreateElement(prefix + ":" + l.local)
	}

	var cont *etree.Element
	for _, c := range arr.ChildElements() {
		if c.Tag == "Seq" || c.Tag == "Bag" || c.Tag == "Alt" {
			cont = c
			break
		}
	}
	if cont == nil {
		cont = arr.CreateElement(rdfPrefix + ":" + l.container)
	}

	removed := false
	added := false
	for _, li := range cont.ChildElements() {
		if li.Tag != "li" {
			continue
		}
		if li.Text() == value {
			added = true // schon vorhanden, nichts zu tun
		} else if remove != "" && li.Text() == remove {
			cont.RemoveChild(li)
			removed = true
		}
	}
	if !added {
		li := cont.CreateElement(rdfPrefix + ":li")
		li.SetText(value)
	}

	switch {
	case removed:
		return "Gegenstück ersetzt", nil
	case !added:
		return "hinzugefügt", nil
	default:
		return "bereits vorhanden", nil
	}
}

// collectNamespaces sammelt alle xmlns-Deklarationen des Dokuments.
// etree v1.8 speichert xmlns:prefix="uri" als Attr{Space: "xmlns", Key: prefix}.
func collectNamespaces(e *etree.Element, m map[string]string) {
	for _, a := range e.Attr {
		if a.Space == "xmlns" {
			m[a.Key] = a.Value
		} else if a.Space == "" && a.Key == "xmlns" {
			m[""] = a.Value
		}
	}
	for _, c := range e.ChildElements() {
		collectNamespaces(c, m)
	}
}

// findByURI findet das erste Element mit lokalName und Namespace-URI.
func findByURI(root *etree.Element, uri, local string) *etree.Element {
	ns := map[string]string{}
	collectNamespaces(root, ns)
	var found *etree.Element
	var walk func(e *etree.Element)
	walk = func(e *etree.Element) {
		if found != nil {
			return
		}
		if e.Space != "" && ns[e.Space] == uri && e.Tag == local {
			found = e
			return
		}
		for _, c := range e.ChildElements() {
			walk(c)
		}
	}
	walk(root)
	return found
}

// prefixForURI liefert den Prefix, unter dem uri im Dokument deklariert ist.
func prefixForURI(root *etree.Element, uri, fallback string) string {
	ns := map[string]string{}
	collectNamespaces(root, ns)
	for p, u := range ns {
		if u == uri {
			return p
		}
	}
	return fallback
}

// ensureNamespace stellt sicher, dass uri im Dokument deklariert ist und
// liefert den zugehörigen Prefix zurück; nötig, wenn eine Tag-Liste in einer
// Datei noch gar nicht existiert.
func ensureNamespace(root, desc *etree.Element, uri string) (string, error) {
	ns := map[string]string{}
	collectNamespaces(root, ns)
	for p, u := range ns {
		if u == uri {
			return p, nil
		}
	}
	p := canonicalPrefixes[uri]
	if p == "" {
		return "", fmt.Errorf("kein Prefix für Namespace %s bekannt", uri)
	}
	if _, taken := ns[p]; taken {
		return "", fmt.Errorf("Prefix %s ist bereits mit anderem Namespace belegt", p)
	}
	desc.CreateAttr("xmlns:"+p, uri)
	return p, nil
}
