package ingest

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nyrrell/heraut/internal/actions"
	"github.com/nyrrell/heraut/internal/store"
)

const (
	maxActionLabel   = 40
	maxActionHeaders = 10
	maxActionHeader  = 1024
	maxActionBody    = 8192
)

// actionRequest is a button as sent: {"label", "url"} at least.
type actionRequest struct {
	Label   string            `json:"label"`
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Confirm bool              `json:"confirm"`
}

var headerName = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")

// checkActions validates the buttons of a message.
func checkActions(in []actionRequest, hosts actions.Hosts) ([]store.Action, *validationError) {
	if len(in) > store.MaxActions {
		return nil, invalid("actions", "has %d buttons, the limit is %d", len(in), store.MaxActions)
	}
	out := make([]store.Action, 0, len(in))
	for i, a := range in {
		field := func(name string) string { return "actions[" + strconv.Itoa(i) + "]." + name }
		a.Label = strings.TrimSpace(a.Label)
		if a.Label == "" || utf8.RuneCountInString(a.Label) > maxActionLabel {
			return nil, invalid(field("label"), "is required, %d characters at most", maxActionLabel)
		}
		if a.Type == "" {
			a.Type = store.ActionTypeHTTP
		}
		if err := checkURL(field("url"), a.URL); err != nil {
			return nil, err
		}
		if a.URL == "" {
			return nil, invalid(field("url"), "is required")
		}
		switch a.Type {
		case store.ActionTypeView:
			if a.Method != "" || len(a.Headers) > 0 || a.Body != "" {
				return nil, invalid(field("type"), "a view action only opens its url: no method, headers or body")
			}
		case store.ActionTypeHTTP:
			u, _ := url.Parse(a.URL)
			if u.User != nil {
				return nil, invalid(field("url"), "must not hold credentials (use headers)")
			}
			if len(hosts) == 0 {
				return nil, invalid(field("url"), "http actions are disabled on this server (HERAUT_ACTION_HOSTS)")
			}
			if !hosts.Allows(u) {
				return nil, invalid(field("url"), "host %s is not in HERAUT_ACTION_HOSTS", u.Host)
			}
			a.Method = strings.ToUpper(strings.TrimSpace(a.Method))
			switch a.Method {
			case "":
				a.Method = http.MethodPost
			case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				return nil, invalid(field("method"), "must be GET, POST, PUT, PATCH or DELETE")
			}
			if len(a.Headers) > maxActionHeaders {
				return nil, invalid(field("headers"), "%d headers at most", maxActionHeaders)
			}
			for k, v := range a.Headers {
				if !headerName.MatchString(k) || strings.EqualFold(k, "Host") || strings.EqualFold(k, "Content-Length") {
					return nil, invalid(field("headers"), "bad header name %q", k)
				}
				if len(v) > maxActionHeader || strings.ContainsAny(v, "\r\n") {
					return nil, invalid(field("headers"), "bad value for header %q", k)
				}
			}
			if len(a.Body) > maxActionBody {
				return nil, invalid(field("body"), "is longer than %d bytes", maxActionBody)
			}
		default:
			return nil, invalid(field("type"), "must be http or view")
		}
		out = append(out, store.Action{
			Label: a.Label, Type: a.Type, URL: a.URL, Method: a.Method,
			Headers: a.Headers, Body: a.Body, Confirm: a.Confirm,
		})
	}
	return out, nil
}
