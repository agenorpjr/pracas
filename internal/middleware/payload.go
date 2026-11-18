package middleware

import (
	"bytes"
	"io"
	"net/http"
)

// MaxPayloadSize defines the maximum allowed request body size (1 MB).
const MaxPayloadSize = 1 << 20 // 1048576 bytes

// PayloadLimit returns a middleware that limits the request body size.
// It returns 413 Request Entity Too Large when the limit is exceeded.
func PayloadLimit(maxSize int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil || r.Body == http.NoBody {
				next.ServeHTTP(w, r)
				return
			}

			// Read the body with a size limit.
			body := http.MaxBytesReader(w, r.Body, maxSize)
			data, err := io.ReadAll(body)
			if err != nil {
				http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
				return
			}

			// Replace the body with the limited data so handlers can read it.
			r.Body = io.NopCloser(bytes.NewReader(data))
			r.ContentLength = int64(len(data))

			next.ServeHTTP(w, r)
		})
	}
}
