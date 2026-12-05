// Package logging builds the structured logger and masks secrets in the
// values heraut logs.
//
// Rule: request headers are never logged, and URLs are always passed
// through RedactURL first. Senders put their token in the query string
// (?token=, as old Gotify scripts still do, though it is refused) or in
// the path (Discord /api/webhooks/{id}/{token}).
package logging

import (
	"io"
	"log/slog"
	"net/url"
	"strings"
)

// Redacted replaces every masked secret.
const Redacted = "***"

// secretQueryKeys are query parameters that carry a credential: ingest
// tokens (?token=, from old Gotify scripts), the OIDC authorization code and state, and the
// rescue login code. Keys are compared case-insensitively.
var secretQueryKeys = map[string]bool{
	"token": true,
	"code":  true,
	"state": true,
}

// New returns a JSON logger writing to w.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

// RedactURL returns the path and query of u with credentials masked.
// The scheme and host are left out: they carry no useful information for a
// request log.
func RedactURL(u *url.URL) string {
	path := redactPath(u.EscapedPath())
	if u.RawQuery == "" {
		return path
	}
	return path + "?" + redactQuery(u.RawQuery)
}

// redactPath masks the token segment of Discord-style webhook paths:
// /api/webhooks/{id}/{token}[/...]. The "webhooks" segment is looked for
// anywhere, whatever its case or escaping: a non-canonical path
// ("//api/webhooks/…", "/api/./webhooks/…") is redirected by the router,
// and logged as it came.
func redactPath(path string) string {
	segments := strings.Split(path, "/")
	masked := false
	for i := 0; i+2 < len(segments); i++ {
		seg := segments[i]
		if decoded, err := url.PathUnescape(seg); err == nil {
			seg = decoded
		}
		if strings.EqualFold(seg, "webhooks") && segments[i+2] != "" {
			segments[i+2] = Redacted
			masked = true
		}
	}
	if !masked {
		return path
	}
	return strings.Join(segments, "/")
}

// redactQuery masks the value of secret parameters. It works on the raw
// query so that the order and encoding of other parameters are kept, and so
// that a malformed query is still masked rather than dropped.
func redactQuery(raw string) string {
	parts := strings.Split(raw, "&")
	for i, part := range parts {
		key, _, hasValue := strings.Cut(part, "=")
		if decoded, err := url.QueryUnescape(key); err == nil {
			key = decoded
		}
		if secretQueryKeys[strings.ToLower(key)] {
			if hasValue {
				parts[i] = part[:strings.IndexByte(part, '=')] + "=" + Redacted
			}
		}
	}
	return strings.Join(parts, "&")
}
