// Package bridge serves the visual-editing bridge script that a frontend loads
// on its preview route. The script is embedded, so the version a site loads is
// the version of the Resotone it talks to — no separate package to keep in sync.
package bridge

import (
	_ "embed"
	"net/http"
)

var (
	//go:embed resotone-bridge.js
	script []byte
	//go:embed resotone-bridge-v2.js
	scriptV2 []byte
)

// Path is where the script is served. The protocol version is in the path, so
// a breaking protocol change gets a new path instead of silently changing the
// behavior of every site that already loads v1.
//
// v1 stays: sites that load it keep the behaviour they were built for.
const (
	Path   = "/bridge/v1/resotone-bridge.js"
	PathV2 = "/bridge/v2/resotone-bridge.js"
)

// Handler serves the v1 script.
func Handler() http.Handler { return serve(script) }

// HandlerV2 serves the v2 script: selection by component key, text edited on
// the page, and a ping Studio uses to tell when the site stopped answering.
func HandlerV2() http.Handler { return serve(scriptV2) }

// serve answers GET and HEAD with one script. It is public (it contains no tenant data) and is
// loaded cross-origin via <script src>, which needs no CORS headers.
func serve(body []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(body)
	})
}
