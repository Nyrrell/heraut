package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// The app's APK is not built with the server: GitHub Actions builds and
// signs it for each tag, and the deployment (nrl-srv) puts the release's
// heraut.apk and version.json in $HERAUT_DATA_DIR/android. Without them,
// heraut offers no app.

// AppVersion is version.json, written by android/build-release.sh.
type AppVersion struct {
	VersionCode int    `json:"version_code"`
	VersionName string `json:"version_name"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// app returns the APK on offer, or fs.ErrNotExist.
func (h *Handler) app() (AppVersion, string, error) {
	if h.appDir == "" {
		return AppVersion{}, "", fs.ErrNotExist
	}
	raw, err := os.ReadFile(filepath.Join(h.appDir, "version.json"))
	if err != nil {
		return AppVersion{}, "", err
	}
	var v AppVersion
	if err := json.Unmarshal(raw, &v); err != nil || v.VersionCode <= 0 || !sha256Pattern.MatchString(v.SHA256) {
		return AppVersion{}, "", fmt.Errorf("android/version.json: invalid (%v)", err)
	}
	apk := filepath.Join(h.appDir, "heraut.apk")
	st, err := os.Stat(apk)
	if err != nil {
		return AppVersion{}, "", err
	}
	if v.Size != 0 && st.Size() != v.Size {
		return AppVersion{}, "", fmt.Errorf("android/heraut.apk: %d bytes, version.json says %d", st.Size(), v.Size)
	}
	v.Size = st.Size()
	return v, apk, nil
}

// handleApp serves GET /api/v1/native/app: the version on offer (404 if
// none). Any session: the web settings show the download link with it.
func (h *Handler) handleApp(w http.ResponseWriter, r *http.Request) {
	v, _, err := h.app()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			h.log.Error("android app", "error", err)
		}
		writeError(w, http.StatusNotFound, "no_app", "this server offers no Android app")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version_code": v.VersionCode, "version_name": v.VersionName, "sha256": v.SHA256, "size": v.Size,
		"url": "/api/v1/native/app.apk",
	})
}

// handleAPK serves GET /api/v1/native/app.apk, to the browser (first
// install, session cookie) and to the app's updater (Bearer).
func (h *Handler) handleAPK(w http.ResponseWriter, r *http.Request) {
	v, path, err := h.app()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			h.log.Error("android app", "error", err)
		}
		writeError(w, http.StatusNotFound, "no_app", "this server offers no Android app")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		h.internal(w, "android apk", err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		h.internal(w, "android apk", err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="heraut-%d.apk"`, v.VersionCode))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", st.ModTime(), f)
}
