package transport

import (
	"log"
	"net/http"
	"time"
)

// LoggingMiddleware records every request for the NBE Audit Trail
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Process the request
		next.ServeHTTP(w, r)

		// Log what the audit trail needs: method, path, latency and client IP
		log.Printf(
			"METHOD: %s | PATH: %s | DURATION: %v | IP: %s",
			r.Method,
			r.URL.Path,
			time.Since(start),
			r.RemoteAddr,
		)
	})
}

// RecoveryMiddleware prevents the server from crashing on unexpected errors
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("[CRITICAL] Panic Recovered: %v", err)
				http.Error(w, "Internal Security Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
