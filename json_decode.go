package polar

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"unicode/utf8"
)

// trimJSONSpace removes only RFC 8259 JSON whitespace (space, tab, CR, LF).
func trimJSONSpace(b []byte) []byte {
	start := 0
	for start < len(b) && isJSONSpace(b[start]) {
		start++
	}
	end := len(b)
	for end > start && isJSONSpace(b[end-1]) {
		end--
	}
	return b[start:end]
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func decodeStrictJSON(body []byte, dst any) error {
	if !utf8.Valid(body) {
		return ErrInvalidJSON
	}
	trimmed := trimJSONSpace(body)
	if len(trimmed) == 0 {
		return ErrInvalidJSON
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if err := dec.Decode(dst); err != nil {
		return ErrInvalidJSON
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return ErrInvalidJSON
	}
	return nil
}

// decodeJSONObject parses a single RFC 8259 JSON object from data, rejecting
// invalid UTF-8, non-JSON whitespace, trailing tokens, unpaired surrogate
// escapes in keys, and duplicate member names (including Unicode-escaped
// duplicates). Unknown distinct member names are preserved in the returned map.
func decodeJSONObject(data []byte) (map[string]json.RawMessage, error) {
	if !utf8.Valid(data) {
		return nil, ErrInvalidJSON
	}
	trimmed := trimJSONSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, ErrInvalidJSON
	}
	if hasUnpairedSurrogateEscape(trimmed) {
		return nil, ErrInvalidJSON
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return nil, ErrInvalidJSON
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, ErrInvalidJSON
	}

	obj := make(map[string]json.RawMessage)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, ErrInvalidJSON
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, ErrInvalidJSON
		}
		if _, dup := obj[key]; dup {
			return nil, ErrInvalidJSON
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, ErrInvalidJSON
		}
		if err := validateUniqueJSONKeys(val); err != nil {
			return nil, ErrInvalidJSON
		}
		obj[key] = val
	}

	endTok, err := dec.Token()
	if err != nil {
		return nil, ErrInvalidJSON
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return nil, ErrInvalidJSON
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, ErrInvalidJSON
	}
	return obj, nil
}

// validateUniqueJSONKeys recursively validates that every JSON object inside
// raw (including nested objects and objects inside arrays) has unique member
// names after JSON string unescaping.
func validateUniqueJSONKeys(raw json.RawMessage) error {
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 {
		return ErrInvalidJSON
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if err := validateUniqueJSONValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrInvalidJSON
	}
	return nil
}

func validateUniqueJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return ErrInvalidJSON
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return ErrInvalidJSON
			}
			key, ok := keyTok.(string)
			if !ok {
				return ErrInvalidJSON
			}
			if _, dup := seen[key]; dup {
				return ErrInvalidJSON
			}
			seen[key] = struct{}{}
			if err := validateUniqueJSONValue(dec); err != nil {
				return err
			}
		}
		endTok, err := dec.Token()
		if err != nil {
			return ErrInvalidJSON
		}
		if endDelim, ok := endTok.(json.Delim); !ok || endDelim != '}' {
			return ErrInvalidJSON
		}
		return nil
	case '[':
		for dec.More() {
			if err := validateUniqueJSONValue(dec); err != nil {
				return err
			}
		}
		endTok, err := dec.Token()
		if err != nil {
			return ErrInvalidJSON
		}
		if endDelim, ok := endTok.(json.Delim); !ok || endDelim != ']' {
			return ErrInvalidJSON
		}
		return nil
	default:
		return ErrInvalidJSON
	}
}

// hasUnpairedSurrogateEscape scans valid JSON bytes for string literals
// containing an unpaired \uD800-\uDFFF UTF-16 surrogate escape.
func hasUnpairedSurrogateEscape(data []byte) bool {
	inString := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if !inString {
			if b == '"' {
				inString = true
			}
			continue
		}
		if b == '"' {
			inString = false
			continue
		}
		if b != '\\' {
			continue
		}
		if i+1 >= len(data) {
			return false // truncated; decoder will reject
		}
		esc := data[i+1]
		if esc != 'u' {
			i++
			continue
		}
		if i+6 > len(data) {
			return false // truncated; decoder will reject
		}
		code, ok := parseHex4(data[i+2 : i+6])
		if !ok {
			return false // invalid hex; decoder will reject
		}
		i += 5
		if code >= 0xDC00 && code <= 0xDFFF {
			return true // lone low surrogate
		}
		if code >= 0xD800 && code <= 0xDBFF {
			// High surrogate must be followed immediately by \uDC00..\uDFFF.
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return true
			}
			low, ok := parseHex4(data[i+3 : i+7])
			if !ok || low < 0xDC00 || low > 0xDFFF {
				return true
			}
			i += 6
		}
	}
	return false
}

func parseHex4(b []byte) (uint16, bool) {
	v, err := strconv.ParseUint(string(b), 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(v), true
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(trimJSONSpace(raw), []byte("null"))
}

func decodeRequiredString(obj map[string]json.RawMessage, key string) (string, error) {
	raw, ok := obj[key]
	if !ok {
		return "", ErrInvalidJSON
	}
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' || hasUnpairedSurrogateEscape(trimmed) {
		return "", ErrInvalidJSON
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", ErrInvalidJSON
	}
	return s, nil
}

func decodeOptionalString(obj map[string]json.RawMessage, key string) (*string, error) {
	raw, ok := obj[key]
	if !ok || isJSONNull(raw) {
		return nil, nil
	}
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' || hasUnpairedSurrogateEscape(trimmed) {
		return nil, ErrInvalidJSON
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return nil, ErrInvalidJSON
	}
	return &s, nil
}

func decodeOptionalInt64(obj map[string]json.RawMessage, key string) (*int64, error) {
	raw, ok := obj[key]
	if !ok || isJSONNull(raw) {
		return nil, nil
	}
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 || (trimmed[0] != '-' && (trimmed[0] < '0' || trimmed[0] > '9')) {
		return nil, ErrInvalidJSON
	}
	var n int64
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return nil, ErrInvalidJSON
	}
	return &n, nil
}

func decodeOptionalBool(obj map[string]json.RawMessage, key string) (*bool, error) {
	raw, ok := obj[key]
	if !ok || isJSONNull(raw) {
		return nil, nil
	}
	trimmed := trimJSONSpace(raw)
	if !bytes.Equal(trimmed, []byte("true")) && !bytes.Equal(trimmed, []byte("false")) {
		return nil, ErrInvalidJSON
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return nil, ErrInvalidJSON
	}
	return &b, nil
}
