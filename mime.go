package mimetype

import (
	stdmime "mime"
	"slices"
	"strings"

	"github.com/ad3n/mimetype/internal/charset"
	"github.com/ad3n/mimetype/internal/magic"
)

type MIME struct {
	detector  magic.Detector
	parent    *MIME
	mime      string
	extension string
	aliases   []string
	children  []*MIME
}

var (
	plainCharsetMIMEs = charsetMIMEs("text/plain")
	htmlCharsetMIMEs  = charsetMIMEs("text/html")
	xmlCharsetMIMEs   = charsetMIMEs("text/xml")
)

func (m *MIME) String() string {
	return m.mime
}

func (m *MIME) Extension() string {
	return m.extension
}

func (m *MIME) Parent() *MIME {
	return m.parent
}

func (m *MIME) Is(expectedMIME string) bool {
	expectedMIME, _, _ = stdmime.ParseMediaType(expectedMIME)
	found, _, _ := stdmime.ParseMediaType(m.mime)

	if expectedMIME == found {
		return true
	}

	if slices.Contains(m.aliases, expectedMIME) {
		return true
	}

	return false
}

func newMIME(
	mime, extension string,
	detector magic.Detector,
	children ...*MIME) *MIME {
	m := &MIME{
		mime:      mime,
		extension: extension,
		detector:  detector,
		children:  children,
	}

	for _, c := range children {
		c.parent = m
	}

	return m
}

func (m *MIME) alias(aliases ...string) *MIME {
	m.aliases = aliases
	return m
}

func (m *MIME) match(in []byte, readLimit uint32) *MIME {
	m, mediaType := m.matchType(in, readLimit)
	if mediaType == "" {
		return m
	}

	return m.cloneHierarchy(mediaType)
}

func (m *MIME) matchType(in []byte, readLimit uint32) (*MIME, string) {
	for _, c := range m.children {
		if c.detector(in, readLimit) {
			return c.matchType(in, readLimit)
		}
	}

	var label string
	var raw []byte
	var known map[string]string
	switch m.mime {
	case "text/plain":
		label = charset.FromPlain(in[:min(len(in), 1024)])
		known = plainCharsetMIMEs
	case "text/html":
		label, raw = charset.FromHTML(in[:min(len(in), 1024)])
		known = htmlCharsetMIMEs
	case "text/xml":
		label, raw = charset.FromXML(in[:min(len(in), 1024)])
		known = xmlCharsetMIMEs
	}

	if m == root || label == "" && len(raw) == 0 {
		return m, ""
	}

	return m, mimeWithCharset(m.mime, label, raw, known)
}

func (m *MIME) flatten() []*MIME {
	out := []*MIME{m} //nolint:prealloc
	for _, c := range m.children {
		out = append(out, c.flatten()...)
	}

	return out
}

func (m *MIME) hierarchy() string {
	var h strings.Builder
	for m := m; m != nil; m = m.Parent() {
		e := strings.TrimPrefix(m.Extension(), ".")
		if e == "" {
			e = strings.Split(m.String(), "/")[1]
			if m.Is("application/octet-stream") {
				e = "root"
			}
		}

		h.WriteString(">")
		h.WriteString(e)
	}

	return strings.TrimPrefix(h.String(), ">")
}

func (m *MIME) cloneHierarchy(mediaType string) *MIME {
	n := 0
	for p := m; p != nil; p = p.parent {
		n++
	}

	nodes := make([]MIME, n)
	for i, p := 0, m; p != nil; i, p = i+1, p.parent {
		nodes[i] = MIME{
			mime:      p.mime,
			aliases:   p.aliases,
			extension: p.extension,
		}
		if i+1 < n {
			nodes[i].parent = &nodes[i+1]
		}
	}

	nodes[0].mime = mediaType
	return &nodes[0]
}

func (m *MIME) lookup(mime string) *MIME {
	if mime == m.mime {
		return m
	}

	if slices.Contains(m.aliases, mime) {
		return m
	}

	for _, c := range m.children {
		if m := c.lookup(mime); m != nil {
			return m
		}
	}

	return nil
}

func (m *MIME) Extend(detector func(raw []byte, limit uint32) bool, mime, extension string, aliases ...string) {
	mime, _, _ = stdmime.ParseMediaType(mime)
	normalisedAliases := make([]string, len(aliases))
	for i, alias := range aliases {
		normalisedAliases[i], _, _ = stdmime.ParseMediaType(alias)
	}

	c := &MIME{
		mime:      mime,
		extension: extension,
		detector:  detector,
		parent:    m,
		aliases:   normalisedAliases,
	}

	mu.Lock()
	hasCustomDetectors = true
	m.children = append([]*MIME{c}, m.children...)
	mu.Unlock()
}

func charsetMIMEs(mediaType string) map[string]string {
	labels := [...]string{"UTF-8", "utf-16le", "utf-16be", "utf-32le", "utf-32be", "iso-8859-1", "ISO-8859-1", "windows-1252"}
	types := make(map[string]string, len(labels))
	for _, label := range labels {
		types[label] = mediaType + "; charset=" + label
	}

	return types
}

func mimeWithCharset(mime, label string, raw []byte, known map[string]string) string {
	if label == "utf-8" || string(raw) == "utf-8" {
		switch mime {
		case "text/plain":
			return "text/plain; charset=utf-8"
		case "text/html":
			return "text/html; charset=utf-8"
		case "text/xml":
			return "text/xml; charset=utf-8"
		}
	}

	if len(raw) != 0 {
		if mediaType := known[string(raw)]; mediaType != "" {
			return mediaType
		}

		return mime + "; charset=" + string(raw)
	}

	if mediaType := known[label]; mediaType != "" {
		return mediaType
	}

	return mime + "; charset=" + label
}
