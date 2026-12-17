// Package docs serves the hand-written OpenAPI spec and a Swagger UI page.
package docs

import (
	_ "embed"
	"log/slog"
	"net/http"
)

// The spec is compiled into the binary, so it works no matter which
// folder the server is started from.
//
//go:embed openapi.yaml
var spec []byte

// Swagger UI itself is loaded from a CDN, so the browser needs internet
// access, but the Go code needs no extra dependency.
const uiPage = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Storefront API docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({
      url: "/docs/openapi.yaml",
      dom_id: "#swagger-ui",
      persistAuthorization: true
    });
  </script>
</body>
</html>`

// Register adds GET /docs (the UI) and GET /docs/openapi.yaml (the spec).
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write([]byte(uiPage)); err != nil {
			slog.ErrorContext(r.Context(), "write docs page failed", "err", err)
		}
	})

	mux.HandleFunc("GET /docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		if _, err := w.Write(spec); err != nil {
			slog.ErrorContext(r.Context(), "write docs spec failed", "err", err)
		}
	})
}
