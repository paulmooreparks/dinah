package termscanpolicy

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// vlq is the alphabet of a source map's "mappings" field: base64 digits that
// encode numbers, with commas between segments and semicolons between lines.
var vlq = regexp.MustCompile(`^[A-Za-z0-9+/,;]*$`)

// WithoutSourceMapMappings returns text with the value of its "mappings"
// field emptied when text is a version-3 source map whose mappings hold only
// the base64 VLQ alphabet. That field encodes numbers, so a match in it is
// not a word anyone wrote (Software Director's ruling of 8 December 2026).
// Every other field, sources, names, sourcesContent, file, sourceRoot and any
// extra key included, keeps its text and is checked as before. Text that does
// not parse as one JSON object, has no "version" of 3, has either field
// twice, or has anything else in its mappings is returned unchanged, so it
// is checked whole. The emptied value has no line break in it, so the
// result has the same lines as text.
func WithoutSourceMapMappings(text string) string {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return text
	}
	start, end := -1, -1
	versions := 0
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return text
		}
		key, ok := tok.(string)
		if !ok {
			return text
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return text
		}
		after := int(dec.InputOffset())
		before := after - len(raw)
		if before < 0 || text[before:after] != string(raw) {
			return text
		}
		switch key {
		case "version":
			versions++
			if string(raw) != "3" {
				return text
			}
		case "mappings":
			if start >= 0 {
				return text
			}
			if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' || !vlq.Match(raw[1:len(raw)-1]) {
				return text
			}
			start, end = before, after
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return text
	}
	if _, err := dec.Token(); err != io.EOF {
		return text
	}
	if versions != 1 || start < 0 || bytes.ContainsAny([]byte(text[start:end]), "\r\n") {
		return text
	}
	return text[:start] + `""` + text[end:]
}
