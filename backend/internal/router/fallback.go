package router

import (
	"net/http"

	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
)

// jsonFallback lets the ServeMux decide 404 vs 405 (keeping its automatic
// Allow header) but replaces its plain-text body with the JSON error envelope.
func jsonFallback(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(&fallbackWriter{ResponseWriter: w}, r)
	})
}

type fallbackWriter struct {
	http.ResponseWriter
	handled bool
}

func (f *fallbackWriter) WriteHeader(code int) {
	switch code {
	case http.StatusNotFound:
		f.handled = true
		httpx.WriteError(f.ResponseWriter, code, "not_found", "resource not found", nil)
	case http.StatusMethodNotAllowed:
		f.handled = true
		httpx.WriteError(f.ResponseWriter, code, "method_not_allowed", "method not allowed", nil)
	default:
		f.ResponseWriter.WriteHeader(code)
	}
}

func (f *fallbackWriter) Write(b []byte) (int, error) {
	if f.handled {
		return len(b), nil // drop the mux's plain-text body
	}
	return f.ResponseWriter.Write(b)
}
