package httpapi

import (
	"net/http"
	"strings"

	"unesarent/backend/internal/reqmeta"
)

// Inbound menolak karakter NUL (Postgres tidak bisa menyimpannya) dan mencatat asal request.
func Inbound(trustedProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for name, values := range r.URL.Query() {
				if strings.ContainsRune(name+strings.Join(values, ""), 0) {
					writeError(w, http.StatusBadRequest, "invalid_input", "Permintaan berisi karakter yang tidak didukung")
					return
				}
			}
			ctx := reqmeta.With(r.Context(), clientIP(r, trustedProxy), r.UserAgent())
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
