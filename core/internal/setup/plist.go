package setup

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// decodePlist reads an XML property list into nested values: a dict
// becomes map[string]any, an array []any, a data element []byte, a
// boolean bool, and every other scalar its trimmed text.
func decodePlist(raw []byte) (any, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("no property list value: %w", err)
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local != "plist" {
			return decodePlistValue(dec, start)
		}
	}
}

func decodePlistValue(dec *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		return decodePlistDict(dec)
	case "array":
		return decodePlistArray(dec)
	case "true":
		return true, dec.Skip()
	case "false":
		return false, dec.Skip()
	}
	var text string
	if err := dec.DecodeElement(&text, &start); err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	if start.Name.Local == "data" {
		return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	}
	return text, nil
}

func decodePlistDict(dec *xml.Decoder) (map[string]any, error) {
	out := map[string]any{}
	key := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return out, nil
		case xml.StartElement:
			if t.Name.Local == "key" {
				if err := dec.DecodeElement(&key, &t); err != nil {
					return nil, err
				}
				continue
			}
			value, err := decodePlistValue(dec, t)
			if err != nil {
				return nil, err
			}
			out[strings.TrimSpace(key)] = value
		}
	}
}

func decodePlistArray(dec *xml.Decoder) ([]any, error) {
	var out []any
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return out, nil
		case xml.StartElement:
			value, err := decodePlistValue(dec, t)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
	}
}
