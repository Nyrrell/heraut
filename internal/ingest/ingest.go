// Package ingest receives messages from scripts through two APIs:
//
//	POST /api/v1/messages                 native API (nt_ tokens)
//	POST /api/webhooks/{id}/{token}       Discord-compatible subset
//
// Each API only accepts tokens of its own kind. Both share the same
// path: authenticate, rate limit, decode, validate, resolve the channel,
// store. Only the request and response formats differ.
package ingest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nyrrell/heraut/internal/actions"
	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

const (
	maxBody       = 256 << 10
	maxTitle      = 1024
	maxContent    = 20000
	maxAuthor     = 80
	maxDedupeKey  = 128
	maxThreadKey  = 128
	burstPerToken = 20
)

// Handler serves the ingest endpoints.
type Handler struct {
	store   *store.Store
	log     *slog.Logger
	limiter *limiter
	media   *media.Fetcher // nil: image URLs are stored as given (tests)
	icons   *icons.Service // nil: icon names are stored as given (tests)
	// actionHosts: where http actions may go (none: they are refused).
	actionHosts actions.Hosts
}

// SetIcons downloads the icons named as avatars (mdi-server, sh-sonarr…).
func (h *Handler) SetIcons(s *icons.Service) { h.icons = s }

// SetActionHosts allows http actions to these hosts.
func (h *Handler) SetActionHosts(hosts actions.Hosts) { h.actionHosts = hosts }

// New returns the ingest handler. Images are downloaded with m.
func New(st *store.Store, logger *slog.Logger, m *media.Fetcher) *Handler {
	return &Handler{store: st, log: logger, limiter: newLimiter(time.Now), media: m}
}

// Register adds the ingest routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/messages", h.handleNative)
	mux.HandleFunc("POST /api/webhooks/{id}/{token}", h.handleDiscord)
}

// apiError is an error answered to the client. Each API writes it in its
// own format.
type apiError struct {
	status     int
	code       string
	message    string
	field      string
	retryAfter time.Duration
	// format and args: message before formatting, when it has arguments
	// (the preview translates it, french.go).
	format string
	args   []any
}

// newAPIError builds an apiError whose message is format with args.
func newAPIError(status int, code, field, format string, args ...any) *apiError {
	return &apiError{status: status, code: code, field: field,
		message: fmt.Sprintf(format, args...), format: format, args: args}
}

func (e *apiError) Error() string { return e.code + ": " + e.message }

func errInvalid(v *validationError) *apiError {
	return &apiError{status: http.StatusBadRequest, code: "invalid_request", message: v.message, field: v.field,
		format: v.format, args: v.args}
}

var (
	errMissingToken = &apiError{status: http.StatusUnauthorized, code: "missing_token", message: "no token in the request"}
	errBadToken     = &apiError{status: http.StatusUnauthorized, code: "invalid_token", message: "unknown token"}
	errRevoked      = &apiError{status: http.StatusUnauthorized, code: "token_revoked", message: "this token was revoked"}
	errInternal     = &apiError{status: http.StatusInternalServerError, code: "internal", message: "internal error"}
)

func errWrongKind(kind string) *apiError {
	if kind == "gotify" {
		return &apiError{status: http.StatusUnauthorized, code: "wrong_token_kind",
			message: "Gotify tokens are no longer accepted: regenerate this one as a heraut token"}
	}
	return newAPIError(http.StatusUnauthorized, "wrong_token_kind", "",
		"this is a %s token: it cannot be used on this API", kind)
}

// writeHerautError writes the native error format:
// {"error": {"code", "message", "field"}}.
func writeHerautError(w http.ResponseWriter, e *apiError) {
	body := map[string]string{"code": e.code, "message": e.message}
	if e.field != "" {
		body["field"] = e.field
	}
	writeError(w, e, map[string]any{"error": body})
}

func writeError(w http.ResponseWriter, e *apiError, body any) {
	if e.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(e.retryAfter.Seconds()))))
	}
	writeJSON(w, e.status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// authenticate checks the presented secret and that the token belongs to
// this API, then applies the token's rate limit.
func (h *Handler) authenticate(ctx context.Context, kind, plain string) (store.IngestToken, *apiError) {
	if plain == "" {
		return store.IngestToken{}, errMissingToken
	}
	tok, err := h.store.TokenBySecretHash(ctx, tokens.Hash(plain))
	return h.checkToken(tok, err, kind)
}

func (h *Handler) checkToken(tok store.IngestToken, err error, kind string) (store.IngestToken, *apiError) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.IngestToken{}, errBadToken
	case err != nil:
		h.log.Error("token lookup", "error", err)
		return store.IngestToken{}, errInternal
	case tok.Revoked():
		return store.IngestToken{}, errRevoked
	case tok.Kind != kind:
		return store.IngestToken{}, errWrongKind(tok.Kind)
	}
	if ok, wait := h.limiter.allow(tok.ID, tok.RatePerMin); !ok {
		return store.IngestToken{}, &apiError{status: http.StatusTooManyRequests, code: "rate_limited",
			message: fmt.Sprintf("more than %d messages per minute for this token", tok.RatePerMin), retryAfter: wait}
	}
	return tok, nil
}

// bearer returns the token of an "Authorization: Bearer" header.
func bearer(r *http.Request) string {
	scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(value)
}

// limitBody caps the request body. A larger body makes the decoder fail
// with *http.MaxBytesError, reported by decodeError as 413.
func limitBody(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
}

// decodeError turns a body decoding error into an API error.
func decodeError(err error) *apiError {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return newAPIError(http.StatusRequestEntityTooLarge, "body_too_large", "",
			"the body is larger than %d KiB", maxBody>>10)
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return newAPIError(http.StatusBadRequest, "invalid_request", typeErr.Field,
			"expected %s, got %s", typeErr.Type.String(), typeErr.Value)
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return newAPIError(http.StatusBadRequest, "invalid_json", "", "the body is not valid JSON: %s", err.Error())
	}
	var verr *validationError
	if errors.As(err, &verr) {
		return errInvalid(verr) // a custom decoder (Color)
	}
	// Errors of custom decoders (Color, priority) and malformed forms.
	return &apiError{status: http.StatusBadRequest, code: "invalid_request", message: err.Error()}
}

func decodeJSON(r *http.Request, v any) *apiError {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return decodeError(err)
	}
	return nil
}

// submission is a message as decoded from any of the three APIs, before
// validation.
type submission struct {
	channel  string // slug requested by the sender; empty for the token's default
	priority string
	tone     string // "", a store.Tone*, ToneAuto or ToneNone
	// colorTone (Discord format): the tone read from the first embed's
	// color, used when no tone is given; the token's default comes last.
	colorTone     string
	title         string
	content       string
	contentFormat string
	maxContent    int
	embeds        []Embed
	authorName    string
	senderField   string // name of authorName in the API, for errors ("sender" by default)
	authorIcon    string
	// avatar (native API): an image URL, which becomes
	// authorIcon, or an emoji, short text or icon name (mdi-server), which
	// becomes the emoji avatar.
	avatar    string
	clickURL  string
	dedupeKey string
	threadKey string
	// threadFrom (thread_from): where to read the thread key in the
	// message when none is given (DeriveThreadKey).
	threadFrom string
	// stateText is where tone=auto looks for "resolved", "up"...: the text
	// the thread key comes from, else the titles and texts.
	stateText string
	// actions: the buttons (native API).
	actions []actionRequest
}

// ToneAuto asks for the tone success when the message resolves an alert of
// its thread (see accept).
const ToneAuto = "auto"

// ToneNone asks for no tone: neither the embed's color nor the token's
// default applies.
const ToneNone = "none"

// recoveryText is the text tone=auto reads.
func (sub *submission) recoveryText() string {
	if sub.stateText != "" {
		return sub.stateText
	}
	parts := []string{sub.title, sub.content}
	if len(sub.embeds) > 0 {
		parts = append(parts, sub.embeds[0].Title, sub.embeds[0].Description)
	}
	return strings.Join(parts, "\n")
}

// accept validates a submission, checks that the token may post to the
// requested channel, and stores the message.
func (h *Handler) accept(ctx context.Context, tok store.IngestToken, sub submission) (store.Created, store.Channel, *apiError) {
	nm, aerr := h.prepare(sub, tok.Defaults)
	if aerr != nil {
		return store.Created{}, store.Channel{}, aerr
	}
	ch, aerr := h.resolveChannel(ctx, tok, sub.channel)
	if aerr != nil {
		return store.Created{}, store.Channel{}, aerr
	}
	nm.ChannelID = ch.ID
	nm.TokenID = tok.ID
	// After the checks: an unauthorized request never makes heraut fetch.
	if err := h.localizeImages(ctx, tok.Prefix, &nm); err != nil {
		h.log.Error("images", "error", err, "token", tok.Prefix)
		return store.Created{}, store.Channel{}, errInternal
	}
	created, err := h.store.CreateMessage(ctx, nm)
	if err != nil {
		h.log.Error("store message", "error", err, "token", tok.Prefix)
		return store.Created{}, store.Channel{}, errInternal
	}
	if created.Duplicate {
		h.log.Info("duplicate message", "id", created.Message.ID, "channel", ch.Slug, "token", tok.Prefix)
	} else {
		h.log.Info("message created", "id", created.Message.ID, "seq", created.Seq, "channel", ch.Slug,
			"priority", created.Message.Priority, "token", tok.Prefix)
	}
	return created, ch, nil
}

// prepare validates a submission with the token's defaults and turns it
// into the message to store, without touching the store (the preview uses
// it too).
func (h *Handler) prepare(sub submission, defaults store.TokenDefaults) (store.NewMessage, *apiError) {
	// tone=auto: success if the message resolves the alert it supersedes
	// (the store knows); otherwise as without a tone.
	if sub.threadKey == "" && sub.threadFrom != "" {
		text, verr := threadText(sub.threadFrom, sub.title, sub.content, sub.embeds)
		if verr != nil {
			return store.NewMessage{}, errInvalid(verr)
		}
		sub.stateText = text
		sub.threadKey, _ = DeriveThreadKey(sub.threadFrom, sub.title, sub.content, sub.embeds)
	}
	auto := sub.tone == ToneAuto
	if auto {
		sub.tone = ""
	}
	sub.applyDefaults(defaults)
	nm, verr := sub.validate()
	if verr != nil {
		return store.NewMessage{}, errInvalid(verr)
	}
	if nm.Actions, verr = checkActions(sub.actions, h.actionHosts); verr != nil {
		return store.NewMessage{}, errInvalid(verr)
	}
	nm.ResolveTone = auto && nm.ThreadKey != "" && announcesRecovery(sub.recoveryText())
	return nm, nil
}

// applyDefaults fills what the message leaves out with the token's
// defaults. Tone: the message's, else the color's, else the token's;
// ToneNone leaves it empty.
func (sub *submission) applyDefaults(d store.TokenDefaults) {
	if strings.TrimSpace(sub.authorName) == "" {
		sub.authorName = d.Sender
	}
	if strings.TrimSpace(sub.avatar) == "" && sub.authorIcon == "" {
		sub.avatar = d.Avatar
	}
	if sub.priority == "" {
		sub.priority = d.Priority
	}
	switch sub.tone {
	case "":
		sub.tone = cmp.Or(sub.colorTone, d.Tone)
	case ToneNone:
		sub.tone = ""
	}
}

const avatarRule = "must be an http(s) image URL, an emoji, up to 2 letters or an icon name (mdi-…, si-…, sh-…)"

// CheckAvatar reports whether a is a valid avatar: an http(s) image URL,
// one emoji, up to 2 letters or an icon name ("" is valid: none).
func CheckAvatar(a string) error {
	a = strings.TrimSpace(a)
	switch {
	case a == "":
		return nil
	case strings.HasPrefix(a, "http://") || strings.HasPrefix(a, "https://"):
		if err := checkURL("avatar", a); err != nil {
			return err
		}
		return nil
	case validEmojiAvatar(a):
		return nil
	}
	if _, ok := icons.Parse(a); ok {
		return nil
	}
	return invalid("avatar", avatarRule)
}

func (sub *submission) validate() (store.NewMessage, *validationError) {
	sub.title = strings.TrimSpace(sub.title)
	sub.content = strings.TrimSpace(sub.content)
	sub.authorName = strings.TrimSpace(sub.authorName)
	authorEmoji := ""
	if a := strings.TrimSpace(sub.avatar); a != "" {
		if strings.HasPrefix(a, "http://") || strings.HasPrefix(a, "https://") {
			if err := checkURL("avatar", a); err != nil {
				return store.NewMessage{}, err
			}
			sub.authorIcon = a
		} else if ref, ok := icons.Parse(a); ok {
			authorEmoji = ref.String()
		} else if !validEmojiAvatar(a) {
			return store.NewMessage{}, invalid("avatar", avatarRule)
		} else {
			authorEmoji = a
		}
	}
	if sub.maxContent == 0 {
		sub.maxContent = maxContent
	}
	if sub.priority == "" {
		sub.priority = store.PriorityNormal
	}
	switch sub.priority {
	case store.PrioritySilent, store.PriorityNormal, store.PriorityUrgent:
	default:
		return store.NewMessage{}, invalid("priority", "must be silent, normal or urgent")
	}
	if !store.ValidTone(sub.tone) {
		return store.NewMessage{}, invalid("tone", "must be success, info, warning, error, auto or none")
	}
	for _, err := range []*validationError{
		checkLen("title", sub.title, maxTitle),
		checkLen("content", sub.content, sub.maxContent),
		checkLen(cmp.Or(sub.senderField, "sender"), sub.authorName, maxAuthor),
		checkLen("dedupe_key", sub.dedupeKey, maxDedupeKey),
		checkLen("thread_key", sub.threadKey, maxThreadKey),
		checkURL("click_url", sub.clickURL),
		checkURL("avatar_url", sub.authorIcon),
	} {
		if err != nil {
			return store.NewMessage{}, err
		}
	}
	embeds, err := normalizeEmbeds(sub.embeds)
	if err != nil {
		return store.NewMessage{}, err
	}
	if sub.title == "" && sub.content == "" && len(sub.embeds) == 0 {
		return store.NewMessage{}, invalid("", "the message is empty: give a title, a content or an embed")
	}
	return store.NewMessage{
		Priority: sub.priority, Tone: sub.tone, Title: sub.title, Content: sub.content, ContentFormat: sub.contentFormat,
		Embeds: embeds, AuthorName: sub.authorName, AuthorIcon: sub.authorIcon, AuthorEmoji: authorEmoji, ClickURL: sub.clickURL,
		DedupeKey: sub.dedupeKey, ThreadKey: strings.TrimSpace(sub.threadKey),
	}, nil
}

// resolveChannel returns the channel a message goes to: the token's default
// channel, or the requested one if the token's allow list permits it.
func (h *Handler) resolveChannel(ctx context.Context, tok store.IngestToken, slug string) (store.Channel, *apiError) {
	var (
		ch  store.Channel
		err error
	)
	if slug == "" {
		ch, err = h.store.ChannelByID(ctx, tok.DefaultChannelID)
	} else {
		ch, err = h.store.ChannelBySlug(ctx, slug)
	}
	if errors.Is(err, store.ErrNotFound) {
		return store.Channel{}, newAPIError(http.StatusNotFound, "unknown_channel", "channel", "no channel %q", slug)
	}
	if err != nil {
		h.log.Error("channel lookup", "error", err)
		return store.Channel{}, errInternal
	}
	if ch.ID != tok.DefaultChannelID && !tok.Allowed.Allows(ch.ID) {
		return store.Channel{}, newAPIError(http.StatusForbidden, "channel_forbidden", "channel",
			"this token may not post to %q", ch.Slug)
	}
	return ch, nil
}

// validEmojiAvatar accepts what fits in a round avatar: one emoji (with its
// modifiers and joiners) or up to 2 letters or digits, without spaces.
func validEmojiAvatar(s string) bool {
	if len(s) > 64 {
		return false
	}
	letters, symbols := 0, 0
	for _, r := range s {
		switch {
		case unicode.IsSpace(r) || unicode.IsControl(r):
			return false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			letters++
		default:
			symbols++
		}
	}
	if symbols == 0 {
		return letters <= 2
	}
	// An emoji: some code points (ZWJ sequences, skin tones, flags), but
	// no words mixed in.
	return letters == 0 && utf8.RuneCountInString(s) <= 16
}
