package gotifyws

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"github.com/nyrrell/heraut/internal/store"
)

// defaultColor is used for channels without a color.
const defaultColor = 0x5865f2

const iconSize = 96

// handleIcon serves /gotify/icon/{appid}.png: a disc in the channel's
// color, as the application image. The app loads images without its token,
// so this route is public; it reveals only a color.
func (h *Handler) handleIcon(w http.ResponseWriter, r *http.Request) {
	raw, ok := strings.CutSuffix(r.PathValue("file"), ".png")
	appID, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil {
		http.NotFound(w, r)
		return
	}
	ch, err := h.store.ChannelByAppID(r.Context(), appID)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.internal(w, "icon", err)
		return
	}
	c := defaultColor
	if ch.Color != nil {
		c = *ch.Color
	}
	body := disc(c)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// disc draws a filled circle of color rgb on a transparent square.
func disc(rgb int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	fill := color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
	const r = iconSize / 2
	for y := range iconSize {
		for x := range iconSize {
			dx, dy := x-r, y-r
			if dx*dx+dy*dy <= r*r {
				img.SetNRGBA(x, y, fill)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
