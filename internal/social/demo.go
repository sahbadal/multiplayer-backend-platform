package social

import (
	_ "embed"
	"net/http"
)

//go:embed demo/index.html
var demoPage []byte

// serveDemo serves a small browser client that walks two players through
// login → queue → match → match end. Mounted only when DEV_MODE=true.
func serveDemo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(demoPage)
}
