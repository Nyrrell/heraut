package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/store"
)

// settingsDevice resolves {id} of /devices/{id}/channel-settings, where
// "current" is the device of the request. Any device may be configured
// from the web client: the Gotify app has no screen for it.
func settingsDevice(r *http.Request) (int64, bool) {
	raw := r.PathValue("id")
	if raw == "current" {
		p, _ := auth.FromContext(r.Context())
		return p.Device.ID, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0
}

// modesJSON uses string keys, as JSON objects require.
func modesJSON(m map[int64]string) map[string]string {
	out := make(map[string]string, len(m))
	for ch, mode := range m {
		out[strconv.FormatInt(ch, 10)] = mode
	}
	return out
}

// handleGetChannelSettings answers {"<channel_id>": "normal"|"silent"|"mute"}
// for the channels where the device overrides the channel's default.
func (h *Handler) handleGetChannelSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := settingsDevice(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	modes, err := h.store.DeviceChannelModes(r.Context(), id)
	if err != nil {
		h.fail(w, "device", err)
		return
	}
	writeJSON(w, http.StatusOK, modesJSON(modes))
}

// handlePutChannelSettings changes some settings: {"3": "mute", "4": null}
// (null goes back to the channel's default). Channels not listed keep
// their setting.
func (h *Handler) handlePutChannelSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := settingsDevice(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	var req map[string]*string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", `body must be {"<channel_id>": "normal"|"silent"|"mute"|null}`)
		return
	}
	modes := make(map[int64]string, len(req))
	for k, v := range req {
		ch, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "keys must be channel ids")
			return
		}
		if v != nil {
			modes[ch] = *v
		} else {
			modes[ch] = ""
		}
	}
	result, err := h.store.SetDeviceChannelModes(r.Context(), id, modes)
	if errors.Is(err, store.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err != nil {
		h.fail(w, "device or channel", err)
		return
	}
	writeJSON(w, http.StatusOK, modesJSON(result))
}
