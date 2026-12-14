package polar

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

func parseBaseURL(raw string, allowLoopback bool) (*url.URL, error) {
	invalid := &FieldError{Field: "base_url", Err: ErrInvalidURL}
	parsed, authority, err := parseHTTPURL(raw, "base_url")
	if err != nil {
		return nil, invalid
	}
	if strings.Contains(authority, "@") || parsed.User != nil ||
		strings.ContainsAny(raw, "?#") || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return nil, invalid
	}
	if parsed.Scheme == "https" {
		return parsed, nil
	}
	// Compare the raw authority host as well as relying on URL parsing, which
	// can otherwise normalize aliases such as integer or shortened IPv4 forms.
	if allowLoopback && isExactLoopbackAuthority(authority) {
		return parsed, nil
	}
	return nil, invalid
}

func isExactLoopbackAuthority(authority string) bool {
	for _, host := range []string{"127.0.0.1", "[::1]", "localhost"} {
		if len(authority) < len(host) {
			continue
		}
		if !asciiEqualFold(authority[:len(host)], host) {
			continue
		}
		if len(authority) == len(host) {
			return true
		}
		if authority[len(host)] == ':' {
			return true
		}
	}
	return false
}

// parseHTTPSRedirectURL validates that raw is an https:// URL without userinfo,
// control characters, whitespace, or backslashes, returning the validated URL.
func parseHTTPSRedirectURL(raw, field string) (string, error) {
	parsed, authority, err := parseHTTPURL(raw, field)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "https" || strings.Contains(authority, "@") || parsed.User != nil {
		return "", &FieldError{Field: field, Err: ErrInvalidURL}
	}
	return parsed.String(), nil
}

func parseHTTPURL(raw, field string) (*url.URL, string, error) {
	invalid := &FieldError{Field: field, Err: ErrInvalidURL}
	if raw == "" {
		return nil, "", invalid
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.IsSpace(r) || r == '\\' {
			return nil, "", invalid
		}
	}
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return nil, "", invalid
	}
	if !asciiEqualFold(scheme, "https") && !asciiEqualFold(scheme, "http") {
		return nil, "", invalid
	}
	authority := rest
	if idx := strings.IndexAny(rest, "/?#"); idx >= 0 {
		authority = rest[:idx]
	}
	if authority == "" {
		return nil, "", invalid
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.Host == "" || parsed.Hostname() == "" {
		return nil, "", invalid
	}
	if port := parsed.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return nil, "", invalid
		}
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	return parsed, authority, nil
}

// asciiEqualFold compares ASCII strings case-insensitively without Unicode
// fold equivalences (such as U+212A).
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca := a[i]
		cb := b[i]
		if ca == cb {
			continue
		}
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
