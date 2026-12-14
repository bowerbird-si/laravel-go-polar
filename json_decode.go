package polar

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

func decodeStrictJSON(body []byte, dst any) error {
	if !utf8.Valid(body) {
		return ErrInvalidJSON
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(dst); err != nil {
		return ErrInvalidJSON
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return ErrInvalidJSON
	}
	return nil
}

func decodeJSONObject(data []byte) (map[string]json.RawMessage, error) {
	if !utf8.Valid(data) {
		return nil, ErrInvalidJSON
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, ErrInvalidJSON
	}
	var obj map[string]json.RawMessage
	if err := decodeStrictJSON(trimmed, &obj); err != nil || obj == nil {
		return nil, ErrInvalidJSON
	}
	return obj, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func decodeRequiredString(obj map[string]json.RawMessage, key string) (string, error) {
	raw, ok := obj[key]
	if !ok {
		return "", ErrInvalidJSON
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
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
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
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
	trimmed := bytes.TrimSpace(raw)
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
	trimmed := bytes.TrimSpace(raw)
	if !bytes.Equal(trimmed, []byte("true")) && !bytes.Equal(trimmed, []byte("false")) {
		return nil, ErrInvalidJSON
	}
	var b bool
	if err := json.Unmarshal(trimmed, &b); err != nil {
		return nil, ErrInvalidJSON
	}
	return &b, nil
}
