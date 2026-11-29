package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// Management routes (step 7): categories, channels and ingest tokens.
// Creating and updating take the same JSON object; an update starts from
// the current values, so fields left out keep them and null clears the
// nullable ones.

const maxManageBody = 16 << 10

func (h *Handler) registerManage(route func(string, http.HandlerFunc)) {
	route("GET /api/v1/categories", h.handleCategories)
	route("POST /api/v1/categories", h.handleCreateCategory)
	route("PUT /api/v1/arrangement", h.handleArrange)
	// A category declared in a file can change, but for its name.
	route("PATCH /api/v1/categories/{id}", h.handleUpdateCategory)
	route("DELETE /api/v1/categories/{id}", h.unmanaged(store.ManagedCategory, h.handleDeleteCategory))

	route("GET /api/v1/channels", h.handleChannels)
	route("POST /api/v1/channels", h.handleCreateChannel)
	// A channel declared in a file can change, but for its slug.
	route("PATCH /api/v1/channels/{id}", h.handleUpdateChannel)
	route("PUT /api/v1/channels/arrangement", h.handleArrangeChannels)
	route("DELETE /api/v1/channels/{id}", h.unmanaged(store.ManagedChannel, h.handleDeleteChannel))

	route("GET /api/v1/tokens", h.handleTokens)
	route("POST /api/v1/tokens", h.handleCreateToken)
	route("POST /api/v1/images/check", h.handleCheckImage)
	route("PATCH /api/v1/tokens/{id}", h.unmanaged(store.ManagedToken, h.handleUpdateToken))
	// A declared token can still be revoked at once (a leaked secret): the
	// next apply keeps it revoked until the file gives it a new secret.
	route("POST /api/v1/tokens/{id}/revoke", h.handleRevokeToken)
	route("POST /api/v1/tokens/{id}/regenerate", h.unmanaged(store.ManagedToken, h.handleRegenerateToken))
	route("DELETE /api/v1/tokens/{id}", h.unmanaged(store.ManagedToken, h.handleDeleteToken))
}

// unmanaged refuses to change an item declared in a file applied with
// "heraut admin apply": the file is its source of truth.
func (h *Handler) unmanaged(kind string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(r); ok {
			managed, err := h.store.IsManaged(r.Context(), kind, id)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				h.fail(w, kind, err)
				return
			}
			if managed {
				writeError(w, http.StatusConflict, "managed",
					"this "+kind+" is declared in a file applied with \"heraut admin apply\": change it there")
				return
			}
		}
		next(w, r)
	}
}

// decodeBody reads a JSON object into v; unknown fields are refused so
// that a typo does not silently do nothing.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxManageBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

// change answers the errors of a create, update or delete.
func (h *Handler) change(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, store.ErrInUse):
		writeError(w, http.StatusConflict, "in_use", err.Error())
	default:
		h.fail(w, what, err)
	}
}

func notFound(w http.ResponseWriter, what string) {
	writeError(w, http.StatusNotFound, "not_found", what+" not found")
}

// --- categories ---

type categoryBody struct {
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Position int    `json:"position"`
}

func (h *Handler) handleCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.store.Categories(r.Context())
	if err != nil {
		h.fail(w, "categories", err)
		return
	}
	if cats == nil {
		cats = []store.Category{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

func (h *Handler) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var b categoryBody
	if !decodeBody(w, r, &b) {
		return
	}
	var ok bool
	if b.Icon, ok = h.checkIcon(r.Context(), w, b.Icon); !ok {
		return
	}
	c, err := h.store.CreateCategory(r.Context(), store.CategoryFields{Name: b.Name, Icon: b.Icon, Position: b.Position})
	if err != nil {
		h.change(w, "category", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"category": c})
}

func (h *Handler) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "category")
		return
	}
	cats, err := h.store.Categories(r.Context())
	if err != nil {
		h.fail(w, "category", err)
		return
	}
	var b *categoryBody
	var cur store.Category
	for _, c := range cats {
		if c.ID == id {
			cur = c
			b = &categoryBody{Name: c.Name, Icon: c.Icon, Position: c.Position}
		}
	}
	if b == nil {
		notFound(w, "category")
		return
	}
	if !decodeBody(w, r, b) {
		return
	}
	if cur.Managed && strings.TrimSpace(b.Name) != cur.Name {
		writeError(w, http.StatusConflict, "managed",
			"this category is declared in a file applied with \"heraut admin apply\": its name changes there")
		return
	}
	if b.Icon != cur.Icon {
		var ok bool
		if b.Icon, ok = h.checkIcon(r.Context(), w, b.Icon); !ok {
			return
		}
	}
	c, err := h.store.UpdateCategory(r.Context(), id, store.CategoryFields{Name: b.Name, Icon: b.Icon, Position: b.Position})
	if err != nil {
		h.change(w, "category", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"category": c})
}

// handleArrange orders the top level of the sidebar (dragged there):
// {"items": [{"category": id} or {"channel": id}…]}, every category and
// every channel without a category; a channel taken from a category leaves
// it. Declared ones too.
func (h *Handler) handleArrange(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Items []store.Placement `json:"items"`
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if err := h.store.Arrange(r.Context(), b.Items); err != nil {
		h.change(w, "category or channel", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "category")
		return
	}
	if err := h.store.DeleteCategory(r.Context(), id); err != nil {
		h.change(w, "category", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- channels ---

type channelBody struct {
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	CategoryID     *int64 `json:"category_id"`
	Icon           string `json:"icon"`
	Color          *int   `json:"color"`
	Position       int    `json:"position"`
	DefaultMode    string `json:"default_mode"`
	RetentionDays  *int   `json:"retention_days"`
	RetentionCount *int   `json:"retention_count"`
}

func (b channelBody) newChannel() store.NewChannel {
	return store.NewChannel{
		Slug: b.Slug, Name: b.Name, CategoryID: b.CategoryID, Icon: b.Icon, Color: b.Color,
		Position: b.Position, DefaultMode: b.DefaultMode,
		RetentionDays: b.RetentionDays, RetentionCount: b.RetentionCount,
	}
}

func (h *Handler) handleChannels(w http.ResponseWriter, r *http.Request) {
	chans, err := h.store.Channels(r.Context())
	if err != nil {
		h.fail(w, "channels", err)
		return
	}
	if chans == nil {
		chans = []store.Channel{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": chans})
}

func (h *Handler) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var b channelBody
	if !decodeBody(w, r, &b) {
		return
	}
	var ok bool
	if b.Icon, ok = h.checkIcon(r.Context(), w, b.Icon); !ok {
		return
	}
	ch, err := h.store.CreateChannel(r.Context(), b.newChannel())
	if err != nil {
		h.change(w, "category", err) // the only reference a new channel has
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"channel": ch})
}

func (h *Handler) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "channel")
		return
	}
	cur, err := h.store.ChannelByID(r.Context(), id)
	if err != nil {
		h.fail(w, "channel", err)
		return
	}
	b := channelBody{
		Slug: cur.Slug, Name: cur.Name, CategoryID: cur.CategoryID, Icon: cur.Icon, Color: cur.Color,
		Position: cur.Position, DefaultMode: cur.DefaultMode,
		RetentionDays: cur.RetentionDays, RetentionCount: cur.RetentionCount,
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if cur.Managed && b.Slug != cur.Slug {
		writeError(w, http.StatusConflict, "managed",
			"this channel is declared in a file applied with \"heraut admin apply\": its slug changes there")
		return
	}
	if b.Icon != cur.Icon {
		var ok bool
		if b.Icon, ok = h.checkIcon(r.Context(), w, b.Icon); !ok {
			return
		}
	}
	ch, err := h.store.UpdateChannel(r.Context(), id, b.newChannel())
	if err != nil {
		h.change(w, "channel or category", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channel": ch})
}

// handleArrangeChannels puts channels in a category, in order:
// {"category_id": 3, "channels": [ids]} (without a category: handleArrange).
func (h *Handler) handleArrangeChannels(w http.ResponseWriter, r *http.Request) {
	var b struct {
		CategoryID *int64  `json:"category_id"`
		Channels   []int64 `json:"channels"`
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if err := h.store.ArrangeChannels(r.Context(), b.CategoryID, b.Channels); err != nil {
		h.change(w, "channel or category", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "channel")
		return
	}
	if err := h.store.DeleteChannel(r.Context(), id); err != nil {
		h.change(w, "channel", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- ingest tokens ---

// tokenJSON never holds the secret: only its prefix.
func tokenJSON(t store.IngestToken) map[string]any {
	ids := t.Allowed.IDs
	if ids == nil {
		ids = []int64{}
	}
	out := map[string]any{
		"id":                 t.ID,
		"name":               t.Name,
		"kind":               t.Kind,
		"managed":            t.Managed,
		"prefix":             t.Prefix,
		"default_channel_id": t.DefaultChannelID,
		"allow_all":          t.Allowed.All,
		"allowed_channels":   ids,
		"rate_per_min":       t.RatePerMin,
		"default_sender":     t.Defaults.Sender,
		"default_avatar":     t.Defaults.Avatar,
		"default_priority":   t.Defaults.Priority,
		"default_tone":       t.Defaults.Tone,
		"created_at":         t.CreatedAt.UnixMilli(),
		"last_used_at":       msOrNil(t.LastUsedAt),
		"revoked_at":         msOrNil(t.RevokedAt),
	}
	if t.WebhookID != "" {
		out["webhook_id"] = t.WebhookID
	}
	return out
}

func msOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

type tokenBody struct {
	Name             string  `json:"name"`
	Kind             string  `json:"kind"` // creation only
	DefaultChannelID int64   `json:"default_channel_id"`
	AllowAll         bool    `json:"allow_all"`
	AllowedChannels  []int64 `json:"allowed_channels"`
	RatePerMin       int     `json:"rate_per_min"`
	// Defaults of the token's messages ("" for none).
	DefaultSender   string `json:"default_sender"`
	DefaultAvatar   string `json:"default_avatar"`
	DefaultPriority string `json:"default_priority"`
	DefaultTone     string `json:"default_tone"`
}

func (b tokenBody) defaults() store.TokenDefaults {
	return store.TokenDefaults{Sender: b.DefaultSender, Avatar: b.DefaultAvatar,
		Priority: b.DefaultPriority, Tone: b.DefaultTone}
}

// checkDefaults answers 400 for an invalid default avatar (the store
// checks the rest).
func checkDefaults(w http.ResponseWriter, b tokenBody) bool {
	if err := ingest.CheckAvatar(b.DefaultAvatar); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "default_"+err.Error())
		return false
	}
	return true
}

func (b tokenBody) allowList() store.AllowList {
	if b.AllowAll {
		return store.AllowList{All: true}
	}
	return store.AllowList{IDs: b.AllowedChannels}
}

func (h *Handler) handleTokens(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.Tokens(r.Context())
	if err != nil {
		h.fail(w, "tokens", err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, t := range list {
		out[i] = tokenJSON(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

// handleCreateToken answers the secret once; only its hash is kept.
func (h *Handler) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	b := tokenBody{Kind: tokens.KindNative}
	if !decodeBody(w, r, &b) {
		return
	}
	switch b.Kind {
	case tokens.KindNative, tokens.KindDiscord:
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "kind must be native or discord")
		return
	}
	if !checkDefaults(w, b) || !h.checkAvatarImage(w, r, b.DefaultAvatar) {
		return
	}
	gen, err := tokens.Generate(b.Kind)
	if err != nil {
		h.fail(w, "token", err)
		return
	}
	t, err := h.store.CreateToken(r.Context(), store.NewToken{
		Name: b.Name, Kind: gen.Kind, Prefix: gen.Prefix, SecretHash: gen.Hash, WebhookID: gen.WebhookID,
		DefaultChannelID: b.DefaultChannelID, Allowed: b.allowList(), RatePerMin: b.RatePerMin,
		Defaults: b.defaults(),
	})
	if err != nil {
		h.change(w, "channel", err)
		return
	}
	h.log.Info("token created", "token", t.ID, "prefix", t.Prefix, "kind", t.Kind)
	writeJSON(w, http.StatusCreated, map[string]any{"token": tokenJSON(t), "secret": gen.Plain})
}

func (h *Handler) handleUpdateToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "token")
		return
	}
	cur, err := h.store.TokenByID(r.Context(), id)
	if err != nil {
		h.fail(w, "token", err)
		return
	}
	b := tokenBody{
		Name: cur.Name, Kind: cur.Kind, DefaultChannelID: cur.DefaultChannelID,
		AllowAll: cur.Allowed.All, AllowedChannels: cur.Allowed.IDs, RatePerMin: cur.RatePerMin,
		DefaultSender: cur.Defaults.Sender, DefaultAvatar: cur.Defaults.Avatar,
		DefaultPriority: cur.Defaults.Priority, DefaultTone: cur.Defaults.Tone,
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if b.Kind != cur.Kind {
		writeError(w, http.StatusBadRequest, "invalid_request", "the kind of a token cannot change: create a new one")
		return
	}
	if !checkDefaults(w, b) {
		return
	}
	// A new image is downloaded now; one already saved is left alone (its
	// site may be down for a while).
	if b.DefaultAvatar != cur.Defaults.Avatar && !h.checkAvatarImage(w, r, b.DefaultAvatar) {
		return
	}
	t, err := h.store.UpdateToken(r.Context(), id, store.TokenUpdate{
		Name: b.Name, DefaultChannelID: b.DefaultChannelID, Allowed: b.allowList(), RatePerMin: b.RatePerMin,
		Defaults: b.defaults(),
	})
	if err != nil {
		h.change(w, "token or channel", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tokenJSON(t)})
}

// handleRegenerateToken gives a token a new secret, shown once; the old one
// gets a 401 from the next request on. {"native": true} also converts a
// discord token into a heraut one (full native API); an old gotify token
// always becomes one.
func (h *Handler) handleRegenerateToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "token")
		return
	}
	var b struct {
		Native bool `json:"native"`
	}
	if !decodeBody(w, r, &b) {
		return
	}
	cur, err := h.store.TokenByID(r.Context(), id)
	if err != nil {
		h.fail(w, "token", err)
		return
	}
	kind := cur.Kind
	if b.Native || kind == tokens.KindGotify {
		kind = tokens.KindNative
	}
	gen, err := tokens.Generate(kind)
	if err != nil {
		h.fail(w, "token", err)
		return
	}
	t, err := h.store.RegenerateToken(r.Context(), id, store.NewSecret{
		Kind: gen.Kind, Prefix: gen.Prefix, SecretHash: gen.Hash, WebhookID: gen.WebhookID,
	})
	if err != nil {
		h.change(w, "token", err)
		return
	}
	h.log.Info("token regenerated", "token", t.ID, "prefix", t.Prefix, "kind", t.Kind, "from", cur.Kind)
	writeJSON(w, http.StatusOK, map[string]any{"token": tokenJSON(t), "secret": gen.Plain})
}

// handleRevokeToken revokes a token: its next use gets a 401.
func (h *Handler) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "token")
		return
	}
	if err := h.store.RevokeToken(r.Context(), id); err != nil {
		h.fail(w, "token", err)
		return
	}
	t, err := h.store.TokenByID(r.Context(), id)
	if err != nil {
		h.fail(w, "token", err)
		return
	}
	h.log.Info("token revoked", "token", t.ID, "prefix", t.Prefix)
	writeJSON(w, http.StatusOK, map[string]any{"token": tokenJSON(t)})
}

// handleDeleteToken deletes a revoked token (409 in_use otherwise).
func (h *Handler) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "token")
		return
	}
	if err := h.store.DeleteToken(r.Context(), id); err != nil {
		h.change(w, "token", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
