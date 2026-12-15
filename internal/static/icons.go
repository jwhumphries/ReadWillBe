package static

import (
	"embed"
	"io/fs"
	"net/http"
)

// IconsPath is where the notification icons are served. It sits outside
// Base because Vite owns /static/ in dev.
const IconsPath = "/icons/"

//go:embed icons/*.png
var icons embed.FS

// IconHandler serves the notification icons. Mount it at IconsPath + "*".
func IconHandler() (http.Handler, error) {
	sub, err := fs.Sub(icons, "icons")
	if err != nil {
		return nil, err
	}
	files := http.StripPrefix(IconsPath, http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		files.ServeHTTP(w, r)
	}), nil
}
